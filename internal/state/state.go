// Package state persists small bits of user state, such as the last used
// profile and the most recently used profiles, in HodorHome()/state.json.
package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/sjoerdsantema/hodor/internal/paths"
)

const (
	lastProfileKey    = "last_profile"
	recentProfilesKey = "recent_profiles"
)

// MaxRecent is the number of recently used profiles that are kept.
const MaxRecent = 10

// State is the content of state.json. Keys this version does not know are
// kept and written back unchanged by Save.
type State struct {
	LastProfile    string   `json:"last_profile"`
	RecentProfiles []string `json:"recent_profiles"`

	extra map[string]json.RawMessage
}

// Path returns the location of the state file.
func Path() string {
	return filepath.Join(paths.HodorHome(), "state.json")
}

// Load reads the state file. A missing file gives an empty State. An
// old-format file with only last_profile loads too; its last profile then
// counts as the only recent profile. Fields with an unexpected type are
// ignored. Only an unreadable file or invalid JSON is an error.
func Load() (*State, error) {
	s := &State{extra: map[string]json.RawMessage{}}
	b, err := os.ReadFile(Path())
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s.extra); err != nil {
		s.extra = map[string]json.RawMessage{}
		return s, err
	}
	if raw, ok := s.extra[lastProfileKey]; ok {
		_ = json.Unmarshal(raw, &s.LastProfile)
		delete(s.extra, lastProfileKey)
	}
	raw, hasRecent := s.extra[recentProfilesKey]
	if hasRecent {
		var names []string
		if json.Unmarshal(raw, &names) == nil {
			s.RecentProfiles = normalize(names)
		}
		delete(s.extra, recentProfilesKey)
	} else if s.LastProfile != "" {
		s.RecentProfiles = []string{s.LastProfile}
	}
	return s, nil
}

// RecordUse makes name the last profile and moves it to the front of the
// recent profiles (deduplicated, at most MaxRecent).
func (s *State) RecordUse(name string) {
	if name == "" {
		return
	}
	s.LastProfile = name
	s.RecentProfiles = normalize(append([]string{name}, s.RecentProfiles...))
}

// Save writes the state atomically with mode 0600 in a 0700 directory.
func (s *State) Save() error {
	m := make(map[string]any, len(s.extra)+2)
	for k, v := range s.extra {
		m[k] = v
	}
	m[lastProfileKey] = s.LastProfile
	recent := s.RecentProfiles
	if recent == nil {
		recent = []string{}
	}
	m[recentProfilesKey] = recent
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(Path(), append(b, '\n'))
}

// LastProfile returns the last successfully used profile, or "" when unknown.
// A missing or unreadable state file is not an error.
func LastProfile() string {
	s, _ := Load()
	return s.LastProfile
}

// RecentProfiles returns the recently used profiles, most recent first. A
// missing or unreadable state file gives nil.
func RecentProfiles() []string {
	s, _ := Load()
	return s.RecentProfiles
}

// RecordUse records name as the most recently used profile and saves the
// state file. A corrupt state file is replaced (unknown keys are lost in
// that case only) rather than failing every assume.
func RecordUse(name string) error {
	s, err := Load()
	if err != nil {
		var serr *json.SyntaxError
		var terr *json.UnmarshalTypeError
		if !errors.As(err, &serr) && !errors.As(err, &terr) {
			return err
		}
		s = &State{extra: map[string]json.RawMessage{}}
	}
	s.RecordUse(name)
	return s.Save()
}

// normalize drops empty and duplicate names (the first occurrence wins) and
// truncates to MaxRecent.
func normalize(names []string) []string {
	seen := make(map[string]bool, len(names))
	out := make([]string, 0, len(names))
	for _, n := range names {
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
		if len(out) == MaxRecent {
			break
		}
	}
	return out
}

// writeFile replaces path atomically with mode 0600 in a 0700 HodorHome.
func writeFile(path string, b []byte) error {
	dir := paths.HodorHome()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".state-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
