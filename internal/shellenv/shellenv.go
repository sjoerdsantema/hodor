// Package shellenv renders the POSIX shell statements that the `lieuwe init`
// wrapper function evals to change the environment of the calling shell.
package shellenv

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// Environment variable names managed by lieuwe.
const (
	AccessKeyID     = "AWS_ACCESS_KEY_ID"
	SecretAccessKey = "AWS_SECRET_ACCESS_KEY"
	SessionToken    = "AWS_SESSION_TOKEN"
	Profile         = "AWS_PROFILE"
	Region          = "AWS_REGION"
	DefaultRegion   = "AWS_DEFAULT_REGION"
	Expiration      = "AWS_CREDENTIAL_EXPIRATION"
	ActiveProfile   = "LIEUWE_ACTIVE_PROFILE"
)

// StaticCredentialVars are the variables holding static role credentials.
var StaticCredentialVars = []string{AccessKeyID, SecretAccessKey, SessionToken, Expiration}

// AllVars lists every variable lieuwe sets, in output order.
var AllVars = []string{AccessKeyID, SecretAccessKey, SessionToken, Profile, Region, DefaultRegion, Expiration, ActiveProfile}

// Quote single-quotes s for POSIX shells. Each embedded single quote closes
// the quoted string, adds an escaped quote and reopens it, so the value is
// taken literally (no expansion, no word splitting).
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Script collects shell statements in order.
type Script struct {
	lines []string
}

// Export adds `export NAME='value'`.
func (s *Script) Export(name, value string) {
	s.lines = append(s.lines, "export "+name+"="+Quote(value))
}

// Unset adds `unset NAME...`.
func (s *Script) Unset(names ...string) {
	if len(names) == 0 {
		return
	}
	s.lines = append(s.lines, "unset "+strings.Join(names, " "))
}

// WriteTo writes the statements, one per line.
func (s *Script) WriteTo(w io.Writer) (int64, error) {
	var b strings.Builder
	for _, l := range s.lines {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	n, err := io.WriteString(w, b.String())
	return int64(n), err
}

// Credentials holds what is exported for a full role assumption.
type Credentials struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	Expiration      time.Time
}

// Var is one environment variable assignment.
type Var struct {
	Name  string
	Value string
}

// AssumeVars returns the variables for a full role assumption, in output
// order, plus the names to remove (the region vars when region is empty).
// It is the single source of the variable set, shared by the shell assume
// path (AssumeScript) and `lieuwe exec`.
func AssumeVars(profile, region string, c Credentials) (set []Var, unset []string) {
	set = []Var{
		{AccessKeyID, c.AccessKeyID},
		{SecretAccessKey, c.SecretAccessKey},
		{SessionToken, c.SessionToken},
		{Profile, profile},
	}
	if region == "" {
		unset = []string{Region, DefaultRegion}
	} else {
		set = append(set, Var{Region, region}, Var{DefaultRegion, region})
	}
	set = append(set,
		Var{Expiration, c.Expiration.UTC().Format(time.RFC3339)},
		Var{ActiveProfile, profile},
	)
	return set, unset
}

// AssumeScript exports static role credentials plus profile and region vars.
func AssumeScript(profile, region string, c Credentials) *Script {
	set, unset := AssumeVars(profile, region, c)
	s := &Script{}
	s.Unset(unset...)
	for _, v := range set {
		s.Export(v.Name, v.Value)
	}
	return s
}

// ChildEnv returns environ with every lieuwe-managed variable, the legacy
// AWS_SECURITY_TOKEN, AWS_DEFAULT_PROFILE and the given extra names removed,
// followed by the set variables. Existing credentials are thus replaced,
// never duplicated.
func ChildEnv(environ []string, set []Var, remove ...string) []string {
	drop := map[string]bool{"AWS_SECURITY_TOKEN": true, "AWS_DEFAULT_PROFILE": true}
	for _, n := range AllVars {
		drop[n] = true
	}
	for _, n := range remove {
		drop[n] = true
	}
	out := make([]string, 0, len(environ)+len(set))
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		if !drop[name] {
			out = append(out, kv)
		}
	}
	for _, v := range set {
		out = append(out, v.Name+"="+v.Value)
	}
	return out
}

// ProfileOnlyScript exports AWS_PROFILE, the region vars and
// LIEUWE_ACTIVE_PROFILE and unsets the static credential vars, so SDKs
// resolve credentials from the profile's sso_* settings themselves.
func ProfileOnlyScript(profile, region string) *Script {
	s := &Script{}
	s.Unset(StaticCredentialVars...)
	s.Export(Profile, profile)
	exportRegion(s, region)
	s.Export(ActiveProfile, profile)
	return s
}

// UnsetScript unsets every variable lieuwe manages.
func UnsetScript() *Script {
	s := &Script{}
	s.Unset(AllVars...)
	return s
}

func exportRegion(s *Script, region string) {
	if region == "" {
		s.Unset(Region, DefaultRegion)
		return
	}
	s.Export(Region, region)
	s.Export(DefaultRegion, region)
}

// ExpiryWarning returns a one-line warning when the credentials expiring at
// expiration (RFC3339) have less than threshold left, or "" otherwise.
func ExpiryWarning(profile, expiration string, now time.Time, threshold time.Duration) string {
	if expiration == "" {
		return ""
	}
	exp, err := time.Parse(time.RFC3339, expiration)
	if err != nil {
		return ""
	}
	left := exp.Sub(now)
	if left >= threshold {
		return ""
	}
	who := "the active profile"
	refresh := "lieuwe <profile>"
	if profile != "" {
		who = profile
		refresh = "lieuwe " + profile
	}
	if left <= 0 {
		return fmt.Sprintf("lieuwe: credentials for %s expired %s ago – run %s to refresh", who, ShortDuration(-left), refresh)
	}
	return fmt.Sprintf("lieuwe: credentials for %s expire in %s – run %s to refresh", who, ShortDuration(left), refresh)
}

// ShortDuration renders a positive duration compactly: 42s, 37m, 1h05m, 3d.
func ShortDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Round(time.Second)/time.Second))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Round(time.Minute)/time.Minute))
	}
	if d < 48*time.Hour {
		m := int(d.Round(time.Minute) / time.Minute)
		return fmt.Sprintf("%dh%02dm", m/60, m%60)
	}
	return fmt.Sprintf("%dd", int(d/(24*time.Hour)))
}
