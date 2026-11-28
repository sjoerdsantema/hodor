// Package browser builds and runs the macOS `open` command that opens a URL
// in the browser of choice, optionally in a separate Chromium user-data dir
// per profile so that console sessions of different accounts don't mix.
package browser

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Default opens the URL in the system default browser.
const Default = "default"

// URLPlaceholder replaces the URL whenever an argv is shown to the user.
const URLPlaceholder = "<url>"

// userDataDirFlag is the Chromium flag that selects the profile directory.
const userDataDirFlag = "--user-data-dir="

type app struct {
	name     string // macOS application name for `open -a`
	isolates bool   // supports --user-data-dir
}

var apps = map[string]app{
	"chrome":  {"Google Chrome", true},
	"brave":   {"Brave Browser", true},
	"edge":    {"Microsoft Edge", true},
	"arc":     {"Arc", false},
	"firefox": {"Firefox", false},
	"safari":  {"Safari", false},
}

// Names lists the accepted browser names.
func Names() []string {
	return []string{Default, "chrome", "brave", "edge", "arc", "firefox", "safari"}
}

// Normalize lowercases a browser name and maps "" to Default.
func Normalize(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return Default
	}
	return name
}

// Supports reports whether the browser can be isolated per profile.
func Supports(name string) bool {
	return apps[Normalize(name)].isolates
}

// UserDataDir is the per-profile Chromium user-data dir under lieuweHome.
// The profile name is hashed so that names with slashes are safe.
func UserDataDir(lieuweHome, profileName string) string {
	sum := sha256.Sum256([]byte(profileName))
	return filepath.Join(lieuweHome, "browser-profiles", hex.EncodeToString(sum[:]))
}

// Command returns the argv that opens url in the browser. It is pure: it
// does not create the user-data dir (Open does) and does not touch the
// system. When isolation is requested for a browser that cannot do it, the
// argv opens the browser without isolation; Warning explains why.
func Command(browser string, isolate bool, profileName, url, lieuweHome string) ([]string, error) {
	browser = Normalize(browser)
	if browser == Default {
		return []string{"open", url}, nil
	}
	a, ok := apps[browser]
	if !ok {
		return nil, fmt.Errorf("unknown browser %q (one of %s)", browser, strings.Join(Names(), ", "))
	}
	if isolate && a.isolates {
		return []string{"open", "-na", a.name, "--args",
			userDataDirFlag + UserDataDir(lieuweHome, profileName), "--no-first-run", url}, nil
	}
	return []string{"open", "-a", a.name, url}, nil
}

// Warning returns a message when isolation was requested but the browser
// does not support it, else "".
func Warning(browser string, isolate bool) string {
	if !isolate || Supports(browser) {
		return ""
	}
	name := Normalize(browser)
	if name == Default {
		name = "the default browser"
	}
	return fmt.Sprintf("%s does not support per-profile isolation (chrome, brave and edge do; see --browser); opening without it", name)
}

// Redact returns a copy of argv with every occurrence of url replaced by
// URLPlaceholder, for display and error messages.
func Redact(argv []string, url string) []string {
	out := make([]string, len(argv))
	for i, a := range argv {
		if url != "" {
			a = strings.ReplaceAll(a, url, URLPlaceholder)
		}
		out[i] = a
	}
	return out
}

// Open creates the user-data dir referenced by argv (0700), then runs argv.
// url is only used to keep it out of error messages.
func Open(argv []string, url string) error {
	if len(argv) == 0 {
		return fmt.Errorf("empty browser command")
	}
	for _, a := range argv {
		if dir, ok := strings.CutPrefix(a, userDataDirFlag); ok {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return fmt.Errorf("creating browser profile dir: %w", err)
			}
			if err := os.Chmod(dir, 0o700); err != nil {
				return fmt.Errorf("creating browser profile dir: %w", err)
			}
		}
	}
	var stderr bytes.Buffer
	c := exec.Command(argv[0], argv[1:]...)
	c.Stderr = &stderr
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if url != "" {
			msg = strings.ReplaceAll(msg, url, URLPlaceholder)
		}
		shown := strings.Join(Redact(argv, url), " ")
		if msg != "" {
			return fmt.Errorf("could not open the browser (%s): %v: %s", shown, err, msg)
		}
		return fmt.Errorf("could not open the browser (%s): %v", shown, err)
	}
	return nil
}
