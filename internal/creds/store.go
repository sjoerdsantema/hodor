package creds

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sjoerdsantema/lieuwe/internal/paths"
	"github.com/zalando/go-keyring"
)

// KeychainService is the macOS Keychain service name under which role
// credentials are stored (account = profile name).
const KeychainService = "lieuwe"

// BackendEnv selects the credential store backend. "file" stores JSON files
// under LieuweHome()/cache/creds; anything else uses the macOS Keychain.
const BackendEnv = "LIEUWE_CREDS_BACKEND"

// Store persists role credentials per profile name.
type Store interface {
	// Load returns the cached credentials. ok is false when nothing is cached.
	Load(profile string) (c Credentials, ok bool, err error)
	Save(profile string, c Credentials) error
	Delete(profile string) error
}

// NewStore returns the store selected by LIEUWE_CREDS_BACKEND.
func NewStore() Store {
	if os.Getenv(BackendEnv) == "file" {
		return fileStore{dir: filepath.Join(paths.LieuweHome(), "cache", "creds")}
	}
	return keychainStore{}
}

type keychainStore struct{}

func (keychainStore) Load(profile string) (Credentials, bool, error) {
	v, err := keyring.Get(KeychainService, profile)
	if errors.Is(err, keyring.ErrNotFound) {
		return Credentials{}, false, nil
	}
	if err != nil {
		return Credentials{}, false, fmt.Errorf("reading credentials from Keychain: %w", err)
	}
	var c Credentials
	if err := json.Unmarshal([]byte(v), &c); err != nil {
		// A corrupt entry is treated as a cache miss and overwritten later.
		return Credentials{}, false, nil
	}
	return c, true, nil
}

func (keychainStore) Save(profile string, c Credentials) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err := keyring.Set(KeychainService, profile, string(b)); err != nil {
		return fmt.Errorf("writing credentials to Keychain: %w", err)
	}
	return nil
}

func (keychainStore) Delete(profile string) error {
	err := keyring.Delete(KeychainService, profile)
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("deleting credentials from Keychain: %w", err)
	}
	return nil
}

type fileStore struct{ dir string }

// path returns dir/<sha256 hex of the profile name>.json.
func (s fileStore) path(profile string) string {
	sum := sha256.Sum256([]byte(profile))
	return filepath.Join(s.dir, hex.EncodeToString(sum[:])+".json")
}

func (s fileStore) Load(profile string) (Credentials, bool, error) {
	b, err := os.ReadFile(s.path(profile))
	if errors.Is(err, os.ErrNotExist) {
		return Credentials{}, false, nil
	}
	if err != nil {
		return Credentials{}, false, err
	}
	var c Credentials
	if err := json.Unmarshal(b, &c); err != nil {
		return Credentials{}, false, nil
	}
	return c, true, nil
}

func (s fileStore) Save(profile string, c Credentials) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(s.dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.dir, ".creds-*")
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
	return os.Rename(tmp, s.path(profile))
}

func (s fileStore) Delete(profile string) error {
	err := os.Remove(s.path(profile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
