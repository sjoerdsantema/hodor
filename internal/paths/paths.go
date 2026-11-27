// Package paths resolves the filesystem locations lieuwe reads and writes,
// honouring environment variable overrides.
package paths

import (
	"os"
	"path/filepath"
	"strings"
)

// AWSConfigFile returns the AWS shared config file path. It honours
// AWS_CONFIG_FILE and defaults to ~/.aws/config.
func AWSConfigFile() string {
	return fromEnv("AWS_CONFIG_FILE", filepath.Join("~", ".aws", "config"))
}

// LieuweHome returns lieuwe's state directory. It honours LIEUWE_HOME and
// defaults to ~/.lieuwe.
func LieuweHome() string {
	return fromEnv("LIEUWE_HOME", filepath.Join("~", ".lieuwe"))
}

// SSOCacheDir returns the SSO token cache directory shared with the AWS CLI.
// It honours LIEUWE_SSO_CACHE_DIR and defaults to ~/.aws/sso/cache.
func SSOCacheDir() string {
	return fromEnv("LIEUWE_SSO_CACHE_DIR", filepath.Join("~", ".aws", "sso", "cache"))
}

func fromEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return ExpandHome(v)
	}
	return ExpandHome(def)
}

// ExpandHome replaces a leading ~ (alone or followed by a path separator)
// with the current user's home directory.
func ExpandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	if p == "~" {
		return home
	}
	return filepath.Join(home, p[2:])
}
