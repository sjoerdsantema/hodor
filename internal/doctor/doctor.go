// Package doctor diagnoses a hodor installation: the binary, the AWS
// config, the shell wrapper, cached SSO sessions and file permissions. It
// only reads local state; it never calls the network or starts a login.
package doctor

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/buildinfo"
	"github.com/sjoerdsantema/hodor/internal/paths"
	"github.com/sjoerdsantema/hodor/internal/shellenv"
	"github.com/sjoerdsantema/hodor/internal/shellrc"
	"github.com/sjoerdsantema/hodor/internal/ssotoken"
)

// Status is the outcome of a check.
type Status string

const (
	OK   Status = "ok"
	Warn Status = "warn"
	Fail Status = "fail"
)

// Check is the result of one diagnostic. Fix is empty when there is nothing
// to do.
type Check struct {
	Name    string `json:"name"`
	Status  Status `json:"status"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

// Failed reports whether any check has status Fail.
func Failed(checks []Check) bool {
	for _, c := range checks {
		if c.Status == Fail {
			return true
		}
	}
	return false
}

// Run executes all checks in a fixed order. Checks that need the AWS config
// are skipped when it cannot be loaded (aws_config already fails then).
func Run() []Check {
	now := time.Now()
	checks := []Check{checkVersion(), checkBinaryPath()}

	cfgPath := paths.AWSConfigFile()
	profiles, err := awsconfig.Load(cfgPath)
	if err != nil {
		checks = append(checks, Check{
			Name:    "aws_config",
			Status:  Fail,
			Message: err.Error(),
			Fix:     "create it or run `hodor sync`",
		})
	} else {
		checks = append(checks, Check{Name: "aws_config", Status: OK, Message: cfgPath})
		checks = append(checks, checkAWSCLIParse(cfgPath))
		sessions, _ := awsconfig.LoadSessions(cfgPath)
		checks = append(checks, checkProfiles(profiles, cfgPath))
		if len(profiles) > 0 {
			checks = append(checks, checkSessions(profiles, sessions))
			checks = append(checks, checkTokens(profiles, sessions, now)...)
		}
		checks = append(checks, checkKubeconfig(profiles))
	}

	checks = append(checks, checkShellWrapper(), checkCachePermissions(), checkAWSCLI())
	return checks
}

func checkVersion() Check {
	c := Check{
		Name:    "version",
		Status:  OK,
		Message: fmt.Sprintf("hodor %s (%s, %s) %s/%s", buildinfo.Version, buildinfo.Commit, buildinfo.Date, runtime.GOOS, runtime.GOARCH),
	}
	if runtime.GOOS != "darwin" {
		c.Status = Fail
		c.Message += "; hodor only supports macOS"
		c.Fix = "run hodor on macOS"
	}
	return c
}

func checkBinaryPath() Check {
	c := Check{Name: "binary_path"}
	self, err := os.Executable()
	if err == nil {
		self = resolve(self)
	}
	found, lookErr := exec.LookPath("hodor")
	switch {
	case lookErr != nil:
		c.Status = Warn
		c.Message = "hodor is not on PATH"
		if err == nil {
			c.Message += " (running " + self + ")"
		}
		c.Fix = "install with `brew install sjoerdsantema/tap/hodor` or add its directory to PATH"
	case err != nil:
		c.Status = Warn
		c.Message = "cannot determine the running executable: " + err.Error()
	default:
		onPath := resolve(found)
		if onPath != self {
			c.Status = Warn
			c.Message = fmt.Sprintf("PATH resolves hodor to %s, but this is %s (stale copy?)", onPath, self)
			c.Fix = "remove the other copy or reorder PATH so both are the same binary"
		} else {
			c.Status = OK
			c.Message = self
		}
	}
	return c
}

func resolve(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

func checkProfiles(profiles []awsconfig.Profile, cfgPath string) Check {
	if len(profiles) == 0 {
		return Check{
			Name:    "sso_profiles",
			Status:  Fail,
			Message: "no SSO profiles in " + cfgPath,
			Fix:     "add an [sso-session NAME] section and run `hodor sync`, or add SSO profiles by hand",
		}
	}
	return Check{Name: "sso_profiles", Status: OK, Message: plural(len(profiles), "SSO profile", "SSO profiles")}
}

func checkSessions(profiles []awsconfig.Profile, sessions []awsconfig.Session) Check {
	var names, legacy []string
	for _, s := range sessions {
		names = append(names, s.Name)
	}
	for _, p := range profiles {
		if p.SSOSessionName == "" {
			legacy = append(legacy, p.Name)
		}
	}
	list := "none"
	if len(names) > 0 {
		list = strings.Join(names, ", ")
	}
	if len(legacy) > 0 {
		return Check{
			Name:   "sso_sessions",
			Status: Warn,
			Message: fmt.Sprintf("sessions: %s; %s legacy inline sso_start_url: %s",
				list, plural(len(legacy), "profile uses", "profiles use"), strings.Join(legacy, ", ")),
			Fix: "move sso_start_url and sso_region into an [sso-session NAME] section and set sso_session = NAME in those profiles",
		}
	}
	return Check{Name: "sso_sessions", Status: OK, Message: "sessions: " + list}
}

// checkTokens reports the cached SSO token of every sso-session used by a
// profile and of every distinct legacy start URL. Only the cache file's
// expiry is read; token contents are never printed.
func checkTokens(profiles []awsconfig.Profile, sessions []awsconfig.Session, now time.Time) []Check {
	used := map[string]bool{}
	legacy := map[string]awsconfig.Profile{}
	for _, p := range profiles {
		if p.SSOSessionName != "" {
			used[p.SSOSessionName] = true
		} else if _, ok := legacy[p.StartURL]; !ok {
			legacy[p.StartURL] = p
		}
	}

	var checks []Check
	for _, s := range sessions {
		if used[s.Name] {
			checks = append(checks, tokenCheck("sso_token:"+s.Name, ssotoken.TargetForSession(s), "hodor login --session "+shQuote(s.Name), now))
		}
	}
	urls := make([]string, 0, len(legacy))
	for u := range legacy {
		urls = append(urls, u)
	}
	sort.Strings(urls)
	for _, u := range urls {
		p := legacy[u]
		checks = append(checks, tokenCheck("sso_token:"+u, ssotoken.TargetForProfile(p), "hodor login --profile "+shQuote(p.Name), now))
	}
	return checks
}

func tokenCheck(name string, t ssotoken.Target, login string, now time.Time) Check {
	c := Check{Name: name, Status: Warn, Fix: "run `" + login + "`"}
	tok, err := ssotoken.ReadToken(t)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		c.Message = "not logged in"
	case err != nil:
		c.Message = "token cache unreadable"
	case tok.AccessToken == "":
		c.Message = "not logged in"
	default:
		exp := tok.Expiry()
		switch {
		case exp.IsZero():
			c.Message = "token has no valid expiry – run hodor login"
		case !exp.After(now):
			c.Message = "expired – run hodor login"
		default:
			c.Status = OK
			c.Fix = ""
			c.Message = "valid for " + shellenv.ShortDuration(exp.Sub(now))
		}
	}
	return c
}

func checkShellWrapper() Check {
	c := Check{Name: "shell_wrapper"}
	rc, err := shellrc.Detect()
	if err != nil {
		c.Status = Warn
		c.Message = err.Error()
		c.Fix = `add eval "$(command hodor init zsh)" (or bash) to the rc file of a supported shell`
		return c
	}
	if f, ok := rc.Installed(); ok {
		c.Status = OK
		c.Message = rc.Shell + ": " + f + " contains hodor init"
		return c
	}
	c.Status = Warn
	c.Message = fmt.Sprintf("%s: no `hodor init` line in %s", rc.Shell, strings.Join(rc.Files, " or "))
	c.Fix = fmt.Sprintf("add %s to %s and open a new shell (running hodor in a terminal offers to do this)", rc.Line(), rc.Target)
	return c
}

// checkCachePermissions walks HodorHome() (settings, state.json and the
// file credential cache) and flags directories accessible by group/others
// and files that are not 0600.
func checkCachePermissions() Check {
	c := Check{Name: "cache_permissions"}
	home := paths.HodorHome()
	if _, err := os.Stat(home); errors.Is(err, fs.ErrNotExist) {
		c.Status = OK
		c.Message = home + " does not exist yet"
		return c
	}

	var badDirs, badFiles []string
	err := filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		perm := info.Mode().Perm()
		switch {
		case d.IsDir():
			if perm&0o077 != 0 {
				badDirs = append(badDirs, p)
			}
		case info.Mode().IsRegular():
			if perm != 0o600 {
				badFiles = append(badFiles, p)
			}
		}
		return nil
	})
	if err != nil {
		c.Status = Warn
		c.Message = "cannot inspect " + home + ": " + err.Error()
		return c
	}
	if len(badDirs) == 0 && len(badFiles) == 0 {
		c.Status = OK
		c.Message = home + " is private (dirs 0700, files 0600)"
		return c
	}

	var parts, fixes []string
	if len(badDirs) > 0 {
		parts = append(parts, plural(len(badDirs), "directory", "directories")+" accessible by group/others: "+strings.Join(badDirs, ", "))
		fixes = append(fixes, "chmod 700 "+quoteAll(badDirs))
	}
	if len(badFiles) > 0 {
		parts = append(parts, plural(len(badFiles), "file", "files")+" not 0600: "+strings.Join(badFiles, ", "))
		fixes = append(fixes, "chmod 600 "+quoteAll(badFiles))
	}
	c.Status = Warn
	c.Message = strings.Join(parts, "; ")
	c.Fix = strings.Join(fixes, " && ")
	return c
}

func checkAWSCLI() Check {
	p, err := exec.LookPath("aws")
	if err != nil {
		return Check{
			Name:    "aws_cli",
			Status:  Warn,
			Message: "aws not found on PATH (optional; hodor does not need it)",
			Fix:     "brew install awscli",
		}
	}
	return Check{Name: "aws_cli", Status: OK, Message: p}
}

func quoteAll(ps []string) string {
	q := make([]string, len(ps))
	for i, p := range ps {
		q[i] = shQuote(p)
	}
	return strings.Join(q, " ")
}

// shQuote single-quotes s for a copy-pasteable fix hint, unless it consists
// only of characters that are safe unquoted.
func shQuote(s string) string {
	if s == "" {
		return shellenv.Quote(s)
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._-/:@+=,", r)) {
			return shellenv.Quote(s)
		}
	}
	return s
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// checkAWSCLIParse finds what makes the AWS CLI (and so kubectl, k9s and
// anything else calling `aws eks get-token`) fail with "Unable to parse
// config file" while hodor still reads the file fine.
func checkAWSCLIParse(cfgPath string) Check {
	c := Check{Name: "aws_cli_parse"}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		c.Status, c.Message = Warn, err.Error()
		return c
	}
	problems := awsconfig.CLIProblems(data)
	if len(problems) == 0 {
		c.Status, c.Message = OK, "the AWS CLI can parse it"
		return c
	}
	c.Status = Fail
	c.Message = "the AWS CLI cannot parse " + cfgPath + ": " + strings.Join(problems, "; ")
	c.Fix = "fix those lines (`hodor sync` removes a BOM and managed profiles that clash with hand-written ones); check with `aws configure list`"
	return c
}
