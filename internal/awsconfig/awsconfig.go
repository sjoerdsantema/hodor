// Package awsconfig reads AWS IAM Identity Center (SSO) profiles from the
// AWS shared config file (~/.aws/config).
package awsconfig

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"

	"gopkg.in/ini.v1"
)

// Profile is an SSO profile with its sso-session (if any) resolved, so that
// sso-session based and legacy inline profiles look the same to callers.
type Profile struct {
	Name           string
	StartURL       string
	SSORegion      string
	AccountID      string
	AccountName    string
	RoleName       string
	Region         string
	SSOSessionName string
	Scopes         []string
}

// ErrProfileNotFound is returned (wrapped) by Find for unknown profile names.
var ErrProfileNotFound = errors.New("unknown profile")

// Load parses the AWS config file at path and returns all SSO profiles
// sorted by name. Non-SSO profiles, and SSO profiles that are incomplete
// (no account id or role name, or a reference to a missing sso-session),
// are skipped.
func Load(path string) ([]Profile, error) {
	f, err := parse(path)
	if err != nil {
		return nil, err
	}

	sessions := map[string]*ini.Section{}
	var profileSections []*ini.Section
	for _, s := range f.Sections() {
		name := s.Name()
		switch {
		case name == "default":
			profileSections = append(profileSections, s)
		case hasPrefixWord(name, "profile"):
			profileSections = append(profileSections, s)
		case hasPrefixWord(name, "sso-session"):
			sessions[strings.TrimSpace(strings.TrimPrefix(name, "sso-session"))] = s
		}
	}

	var profiles []Profile
	for _, s := range profileSections {
		name := s.Name()
		if name != "default" {
			name = strings.TrimSpace(strings.TrimPrefix(name, "profile"))
		}
		p := Profile{
			Name:        name,
			AccountID:   val(s, "sso_account_id"),
			AccountName: val(s, "sso_account_name"),
			RoleName:    val(s, "sso_role_name"),
			Region:      val(s, "region"),
		}
		if sessName := val(s, "sso_session"); sessName != "" {
			sess, ok := sessions[sessName]
			if !ok {
				continue
			}
			p.SSOSessionName = sessName
			p.StartURL = val(sess, "sso_start_url")
			p.SSORegion = val(sess, "sso_region")
			p.Scopes = splitScopes(val(sess, "sso_registration_scopes"))
		} else {
			p.StartURL = val(s, "sso_start_url")
			p.SSORegion = val(s, "sso_region")
		}
		if p.StartURL == "" || p.SSORegion == "" || p.AccountID == "" || p.RoleName == "" {
			continue
		}
		profiles = append(profiles, p)
	}

	sort.Slice(profiles, func(i, j int) bool { return profiles[i].Name < profiles[j].Name })
	return profiles, nil
}

// Session is an [sso-session NAME] section of the AWS config file.
type Session struct {
	Name      string
	StartURL  string
	SSORegion string
	Scopes    []string
}

// LoadSessions parses the AWS config file at path and returns all complete
// sso-session sections (with start URL and sso region) sorted by name.
func LoadSessions(path string) ([]Session, error) {
	f, err := parse(path)
	if err != nil {
		return nil, err
	}
	var sessions []Session
	for _, s := range f.Sections() {
		if !hasPrefixWord(s.Name(), "sso-session") {
			continue
		}
		sess := Session{
			Name:      strings.TrimSpace(strings.TrimPrefix(s.Name(), "sso-session")),
			StartURL:  val(s, "sso_start_url"),
			SSORegion: val(s, "sso_region"),
			Scopes:    splitScopes(val(s, "sso_registration_scopes")),
		}
		if sess.StartURL == "" || sess.SSORegion == "" {
			continue
		}
		sessions = append(sessions, sess)
	}
	sort.Slice(sessions, func(i, j int) bool { return sessions[i].Name < sessions[j].Name })
	return sessions, nil
}

// Find loads the config file at path and returns the profile with exactly
// the given name. Unknown names yield an error wrapping ErrProfileNotFound.
func Find(path, name string) (Profile, error) {
	profiles, err := Load(path)
	if err != nil {
		return Profile{}, err
	}
	if p, ok := Lookup(profiles, name); ok {
		return p, nil
	}
	return Profile{}, fmt.Errorf("%w %q in %s", ErrProfileNotFound, name, path)
}

// ErrDanglingAlias is returned (wrapped) by Resolve when an alias points to a
// profile that is not in the config.
var ErrDanglingAlias = errors.New("alias points to unknown profile")

// DanglingAliasError reports an alias whose target profile does not exist.
type DanglingAliasError struct {
	Alias, Profile string
}

func (e *DanglingAliasError) Error() string {
	return fmt.Sprintf("alias %q points to unknown profile %q", e.Alias, e.Profile)
}

func (e *DanglingAliasError) Unwrap() error { return ErrDanglingAlias }

// Resolve finds a profile by exact name first, then via aliases (alias ->
// profile name). An unknown name yields an error wrapping ErrProfileNotFound;
// an alias to a missing profile yields a *DanglingAliasError. The returned
// profile always carries the real profile name.
func Resolve(profiles []Profile, nameOrAlias string, aliases map[string]string) (Profile, error) {
	if p, ok := Lookup(profiles, nameOrAlias); ok {
		return p, nil
	}
	if target, ok := aliases[nameOrAlias]; ok {
		if p, ok := Lookup(profiles, target); ok {
			return p, nil
		}
		return Profile{}, &DanglingAliasError{Alias: nameOrAlias, Profile: target}
	}
	return Profile{}, fmt.Errorf("%w %q", ErrProfileNotFound, nameOrAlias)
}

// Lookup returns the profile with exactly the given name from profiles.
func Lookup(profiles []Profile, name string) (Profile, bool) {
	for _, p := range profiles {
		if p.Name == name {
			return p, true
		}
	}
	return Profile{}, false
}

// SplitRecent splits profiles into the ones named in recent (in the order of
// recent, i.e. most recent first; names no longer in profiles are skipped)
// and all others (in their original order).
func SplitRecent(profiles []Profile, recent []string) (recentList, rest []Profile) {
	used := make(map[string]bool, len(recent))
	for _, name := range recent {
		if used[name] {
			continue
		}
		if p, ok := Lookup(profiles, name); ok {
			used[name] = true
			recentList = append(recentList, p)
		}
	}
	for _, p := range profiles {
		if !used[p.Name] {
			rest = append(rest, p)
		}
	}
	return recentList, rest
}

func parse(path string) (*ini.File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("AWS config file not found: %s (set AWS_CONFIG_FILE to use another file)", path)
		}
		return nil, fmt.Errorf("reading AWS config file: %w", err)
	}
	f, err := ini.LoadSources(ini.LoadOptions{
		KeyValueDelimiters:      "=",
		SkipUnrecognizableLines: true,
		IgnoreInlineComment:     true,
	}, data)
	if err != nil {
		return nil, fmt.Errorf("parsing AWS config file %s: %w", path, err)
	}
	return f, nil
}

func hasPrefixWord(name, word string) bool {
	if !strings.HasPrefix(name, word) {
		return false
	}
	rest := name[len(word):]
	return len(rest) > 1 && (rest[0] == ' ' || rest[0] == '\t')
}

func val(s *ini.Section, key string) string {
	if !s.HasKey(key) {
		return ""
	}
	return strings.TrimSpace(s.Key(key).String())
}

func splitScopes(v string) []string {
	var out []string
	for _, sc := range strings.Split(v, ",") {
		if sc = strings.TrimSpace(sc); sc != "" {
			out = append(out, sc)
		}
	}
	return out
}
