// Package state persists small bits of user state, such as the last used
// profile, in LieuweHome()/state.json.
package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/sjoerdsantema/lieuwe/internal/paths"
)

const lastProfileKey = "last_profile"

// Path returns the location of the state file.
func Path() string {
	return filepath.Join(paths.LieuweHome(), "state.json")
}

// LastProfile returns the last successfully assumed profile, or "" when
// unknown. A missing or unreadable state file is not an error.
func LastProfile() string {
	m, err := load()
	if err != nil {
		return ""
	}
	var name string
	if raw, ok := m[lastProfileKey]; ok {
		_ = json.Unmarshal(raw, &name)
	}
	return name
}

// SetLastProfile records name as the last used profile. Other keys in the
// state file are preserved.
func SetLastProfile(name string) error {
	m, err := load()
	if err != nil {
		// Corrupt file: start over rather than failing every assume.
		m = map[string]json.RawMessage{}
	}
	raw, err := json.Marshal(name)
	if err != nil {
		return err
	}
	m[lastProfileKey] = raw
	return save(m)
}

func load() (map[string]json.RawMessage, error) {
	b, err := os.ReadFile(Path())
	if errors.Is(err, os.ErrNotExist) {
		return map[string]json.RawMessage{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := map[string]json.RawMessage{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// save writes the state atomically with mode 0600 in a 0700 directory.
func save(m map[string]json.RawMessage) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	dir := paths.LieuweHome()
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
	return os.Rename(tmp, Path())
}
