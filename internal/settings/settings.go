// Package settings manages hodor's user settings file, HodorHome()/config.
//
// The file is INI. Known keys live in the default (unnamed) section; the
// [aliases] section is reserved for profile aliases, and any other section
// or key is preserved untouched when the file is saved.
package settings

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/browser"
	"github.com/sjoerdsantema/hodor/internal/paths"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"gopkg.in/ini.v1"
)

// Known setting keys.
const (
	KeyDefaultRegion     = "default_region"
	KeyDefaultSSOSession = "default_sso_session"
	KeyBrowser           = "browser"
	KeyBrowserIsolation  = "browser_isolation"
	KeyColor             = "color"
)

// AliasesSection is the section reserved for profile aliases.
const AliasesSection = "aliases"

// Browsers lists the accepted values of the browser setting.
var Browsers = browser.Names()

var (
	regionRe  = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]$`)
	sessionRe = regexp.MustCompile(`^[^\s\[\]]+$`)
)

// Key describes a known setting.
type Key struct {
	Name        string
	Description string
	validate    func(string) error
}

// Keys returns the known settings in display order.
func Keys() []Key {
	return []Key{
		{KeyDefaultRegion, "region used when neither --region nor the profile sets one", ValidateRegion},
		{KeyDefaultSSOSession, "sso-session used by login, logout and sync when --session is not given", validateSession},
		{KeyBrowser, "browser for `hodor console`: " + strings.Join(Browsers, ", "), validateBrowser},
		{KeyBrowserIsolation, "open each profile in its own browser session: true or false (default false)", validateBool},
		{KeyColor, "colour output: auto (default, only on a terminal), always or never; HODOR_COLOR and NO_COLOR override it", ValidateColor},
	}
}

// LookupKey returns the known setting called name.
func LookupKey(name string) (Key, bool) {
	for _, k := range Keys() {
		if k.Name == name {
			return k, true
		}
	}
	return Key{}, false
}

// KeyNames returns the names of the known settings.
func KeyNames() []string {
	keys := Keys()
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = k.Name
	}
	return names
}

// ValidateRegion checks that s looks like an AWS region name.
func ValidateRegion(s string) error {
	if !regionRe.MatchString(s) {
		return fmt.Errorf("invalid region %q (expected something like eu-west-1)", s)
	}
	return nil
}

func validateSession(s string) error {
	if !sessionRe.MatchString(s) {
		return fmt.Errorf("invalid sso-session name %q", s)
	}
	return nil
}

func validateBrowser(s string) error {
	for _, b := range Browsers {
		if s == b {
			return nil
		}
	}
	return fmt.Errorf("invalid browser %q (one of %s)", s, strings.Join(Browsers, ", "))
}

func validateBool(s string) error {
	if s != "true" && s != "false" {
		return fmt.Errorf("invalid value %q (true or false)", s)
	}
	return nil
}

// ValidateColor accepts the colour modes auto, always and never.
func ValidateColor(s string) error {
	for _, m := range ui.ModeNames {
		if s == m {
			return nil
		}
	}
	return fmt.Errorf("invalid color %q (one of %s)", s, strings.Join(ui.ModeNames, ", "))
}

// Settings is the typed view of the known settings. Zero values mean unset.
type Settings struct {
	DefaultRegion     string
	DefaultSSOSession string
	Browser           string
	BrowserIsolation  bool
	// Color is auto, always or never; empty when unset.
	Color string
}

// Path returns the location of the settings file.
func Path() string {
	return filepath.Join(paths.HodorHome(), "config")
}

// File is a loaded settings file. It keeps every section and key it read so
// that Save preserves what hodor does not know about.
type File struct {
	path string
	ini  *ini.File
}

// Open reads the settings file. A missing file yields an empty File.
func Open() (*File, error) {
	path := Path()
	f := &File{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		f.ini = ini.Empty(loadOptions())
		return f, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading settings file: %w", err)
	}
	f.ini, err = ini.LoadSources(loadOptions(), data)
	if err != nil {
		return nil, fmt.Errorf("parsing settings file %s: %w", path, err)
	}
	return f, nil
}

func loadOptions() ini.LoadOptions {
	return ini.LoadOptions{
		KeyValueDelimiters:  "=",
		IgnoreInlineComment: true,
	}
}

// Path returns the file's location.
func (f *File) Path() string { return f.path }

func (f *File) defaultSection() *ini.Section {
	return f.ini.Section(ini.DefaultSection)
}

// Get returns the value of a setting and whether it is set.
func (f *File) Get(name string) (string, bool) {
	s := f.defaultSection()
	if !s.HasKey(name) {
		return "", false
	}
	v := strings.TrimSpace(s.Key(name).String())
	return v, v != ""
}

// Set validates and stores a known setting.
func (f *File) Set(name, value string) error {
	k, ok := LookupKey(name)
	if !ok {
		return unknownKey(name)
	}
	value = strings.TrimSpace(value)
	if err := k.validate(value); err != nil {
		return err
	}
	f.defaultSection().Key(name).SetValue(value)
	return nil
}

// Unset removes a known setting. It reports whether it was set.
func (f *File) Unset(name string) (bool, error) {
	if _, ok := LookupKey(name); !ok {
		return false, unknownKey(name)
	}
	s := f.defaultSection()
	had := s.HasKey(name)
	s.DeleteKey(name)
	return had, nil
}

// Values returns the known settings that are set.
func (f *File) Values() map[string]string {
	m := map[string]string{}
	for _, name := range KeyNames() {
		if v, ok := f.Get(name); ok {
			m[name] = v
		}
	}
	return m
}

// Settings returns the typed view of the known settings. Invalid values
// (for example from a hand-edited file) are ignored.
func (f *File) Settings() Settings {
	var s Settings
	if v, ok := f.Get(KeyDefaultRegion); ok && ValidateRegion(v) == nil {
		s.DefaultRegion = v
	}
	if v, ok := f.Get(KeyDefaultSSOSession); ok && validateSession(v) == nil {
		s.DefaultSSOSession = v
	}
	if v, ok := f.Get(KeyBrowser); ok && validateBrowser(v) == nil {
		s.Browser = v
	}
	if v, ok := f.Get(KeyBrowserIsolation); ok {
		s.BrowserIsolation = v == "true"
	}
	if v, ok := f.Get(KeyColor); ok && ValidateColor(v) == nil {
		s.Color = v
	}
	return s
}

// Save writes the file atomically (temp file in the same directory, then
// rename) with mode 0600 in a 0700 directory.
func (f *File) Save() error {
	var buf bytes.Buffer
	if _, err := f.ini.WriteTo(&buf); err != nil {
		return err
	}
	dir := filepath.Dir(f.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, f.path)
}

// Load returns the current settings; zero values when the file is missing.
func Load() (Settings, error) {
	f, err := Open()
	if err != nil {
		return Settings{}, err
	}
	return f.Settings(), nil
}

// ResolveRegion picks the region for a profile: flag > profile region >
// default_region setting > the profile's sso_region. There is no hardcoded
// default. It is the single place where hodor decides a profile's region.
func ResolveRegion(flag string, p awsconfig.Profile, s Settings) string {
	switch {
	case flag != "":
		return flag
	case p.Region != "":
		return p.Region
	case s.DefaultRegion != "":
		return s.DefaultRegion
	}
	return p.SSORegion
}

// SyncRegion picks the region written into profiles generated for an
// sso-session: flag > default_region setting > the session's sso_region.
func SyncRegion(flag string, sess awsconfig.Session, s Settings) string {
	switch {
	case flag != "":
		return flag
	case s.DefaultRegion != "":
		return s.DefaultRegion
	}
	return sess.SSORegion
}

// aliasRe is the accepted form of an alias name.
var aliasRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// ValidateAliasName checks the syntax of an alias name. Collisions with
// subcommands and profile names are checked by the caller.
func ValidateAliasName(name string) error {
	if !aliasRe.MatchString(name) {
		return fmt.Errorf("invalid alias %q (letters, digits, '.', '_' and '-', starting with a letter or digit)", name)
	}
	return nil
}

func (f *File) aliasSection() *ini.Section {
	return f.ini.Section(AliasesSection)
}

// Aliases returns the profile aliases (alias -> profile name). Entries with
// an empty target are skipped.
func (f *File) Aliases() map[string]string {
	m := map[string]string{}
	if !f.hasAliasSection() {
		return m
	}
	for _, k := range f.aliasSection().Keys() {
		if v := strings.TrimSpace(k.String()); v != "" {
			m[k.Name()] = v
		}
	}
	return m
}

func (f *File) hasAliasSection() bool {
	s, err := f.ini.GetSection(AliasesSection)
	return err == nil && s != nil
}

// SetAlias stores alias -> profile after checking the alias syntax.
func (f *File) SetAlias(alias, profile string) error {
	if err := ValidateAliasName(alias); err != nil {
		return err
	}
	profile = strings.TrimSpace(profile)
	if profile == "" {
		return errors.New("alias target must not be empty")
	}
	f.aliasSection().Key(alias).SetValue(profile)
	return nil
}

// RemoveAlias deletes an alias and reports whether it existed.
func (f *File) RemoveAlias(alias string) bool {
	if !f.hasAliasSection() {
		return false
	}
	s := f.aliasSection()
	had := s.HasKey(alias)
	s.DeleteKey(alias)
	return had
}

// CheckKey returns an error naming the known settings when name is not one.
func CheckKey(name string) error {
	if _, ok := LookupKey(name); !ok {
		return unknownKey(name)
	}
	return nil
}

func unknownKey(name string) error {
	names := KeyNames()
	sort.Strings(names)
	return fmt.Errorf("unknown setting %q (known: %s)", name, strings.Join(names, ", "))
}
