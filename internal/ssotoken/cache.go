// Package ssotoken implements the AWS IAM Identity Center (SSO) OIDC device
// authorization login and a token cache that is compatible with the AWS CLI
// v2 (~/.aws/sso/cache/<sha1>.json), so lieuwe and the AWS CLI share one
// SSO session.
package ssotoken

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sjoerdsantema/lieuwe/internal/awsconfig"
	"github.com/sjoerdsantema/lieuwe/internal/paths"
)

// Target identifies the SSO portal to log in to: either an sso-session
// (SessionName set) or a legacy inline profile start URL.
type Target struct {
	SessionName string
	StartURL    string
	Region      string
	Scopes      []string
}

// TargetForProfile returns the SSO login target of a profile.
func TargetForProfile(p awsconfig.Profile) Target {
	return Target{
		SessionName: p.SSOSessionName,
		StartURL:    p.StartURL,
		Region:      p.SSORegion,
		Scopes:      p.Scopes,
	}
}

// TargetForSession returns the SSO login target of an sso-session section.
func TargetForSession(s awsconfig.Session) Target {
	return Target{
		SessionName: s.Name,
		StartURL:    s.StartURL,
		Region:      s.SSORegion,
		Scopes:      s.Scopes,
	}
}

// String describes the target for human messages.
func (t Target) String() string {
	if t.SessionName != "" {
		return fmt.Sprintf("sso-session %s (%s)", t.SessionName, t.StartURL)
	}
	return t.StartURL
}

// CacheKey returns the AWS CLI v2 token cache key: the sha1 hex digest of
// the sso-session name, or of the start URL for legacy profiles.
func (t Target) CacheKey() string {
	if t.SessionName != "" {
		return sha1Hex(t.SessionName)
	}
	return sha1Hex(t.StartURL)
}

// TokenPath returns the token cache file for the target.
func (t Target) TokenPath() string {
	return filepath.Join(paths.SSOCacheDir(), t.CacheKey()+".json")
}

// registrationPath returns lieuwe's own client registration cache file. It
// is keyed separately from the AWS CLI's registration so neither tool
// overwrites the other's client.
func (t Target) registrationPath() string {
	key := strings.Join([]string{"lieuwe-client", t.Region, t.StartURL, t.SessionName, strings.Join(t.Scopes, ",")}, "|")
	return filepath.Join(paths.SSOCacheDir(), sha1Hex(key)+".json")
}

func sha1Hex(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

// Token is a cached SSO access token in the AWS CLI v2 JSON schema.
type Token struct {
	StartURL              string `json:"startUrl"`
	Region                string `json:"region"`
	AccessToken           string `json:"accessToken"`
	ExpiresAt             string `json:"expiresAt"`
	ClientID              string `json:"clientId,omitempty"`
	ClientSecret          string `json:"clientSecret,omitempty"`
	RegistrationExpiresAt string `json:"registrationExpiresAt,omitempty"`
	RefreshToken          string `json:"refreshToken,omitempty"`
}

// Expiry returns the parsed access token expiry (zero if unparsable).
func (t Token) Expiry() time.Time { return parseTime(t.ExpiresAt) }

// registration is a cached OIDC client registration.
type registration struct {
	ClientID     string   `json:"clientId"`
	ClientSecret string   `json:"clientSecret"`
	ExpiresAt    string   `json:"expiresAt"`
	Scopes       []string `json:"scopes,omitempty"`
}

// formatTime renders t in the AWS CLI's RFC3339 UTC form.
func formatTime(t time.Time) string {
	return t.UTC().Truncate(time.Second).Format(time.RFC3339)
}

// parseTime accepts RFC3339 timestamps as well as the "...UTC" suffix older
// AWS CLI versions wrote.
func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "UTC") {
		s = strings.TrimSuffix(s, "UTC") + "Z"
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z0700"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// ReadToken reads the cached token for the target. A missing file returns
// an error satisfying os.IsNotExist.
func ReadToken(t Target) (Token, error) {
	var tok Token
	data, err := os.ReadFile(t.TokenPath())
	if err != nil {
		return tok, err
	}
	if err := json.Unmarshal(data, &tok); err != nil {
		return tok, fmt.Errorf("parsing SSO token cache %s: %w", t.TokenPath(), err)
	}
	return tok, nil
}

func writeToken(t Target, tok Token) error {
	return writeJSON(t.TokenPath(), tok)
}

func readRegistration(t Target) (registration, error) {
	var reg registration
	data, err := os.ReadFile(t.registrationPath())
	if err != nil {
		return reg, err
	}
	err = json.Unmarshal(data, &reg)
	return reg, err
}

func writeRegistration(t Target, reg registration) error {
	return writeJSON(t.registrationPath(), reg)
}

// writeJSON atomically writes v as JSON to path with mode 0600, creating
// the parent directory with mode 0700.
func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating SSO cache dir: %w", err)
	}
	f, err := os.CreateTemp(dir, ".lieuwe-*.tmp")
	if err != nil {
		return fmt.Errorf("writing SSO cache: %w", err)
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("writing SSO cache: %w", err)
	}
	return nil
}
