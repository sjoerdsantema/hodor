// Package shellrc finds the shell startup file that should load the hodor
// shell function, checks whether it already does, and adds the line to it.
package shellrc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrUnsupportedShell is returned by Detect for a $SHELL other than zsh or bash.
var ErrUnsupportedShell = errors.New("unsupported shell")

// marker is matched in rc files to tell whether the wrapper is loaded.
const marker = "hodor init"

// RC describes the startup files of the user's login shell.
type RC struct {
	// Shell is "zsh" or "bash".
	Shell string
	// Files are the startup files searched for an existing hodor init line.
	Files []string
	// Target is the file Install appends to.
	Target string
}

// Line is the startup-file line that loads the hodor function.
func (r RC) Line() string {
	return fmt.Sprintf(`eval "$(command hodor init %s)"`, r.Shell)
}

// Detect returns the startup files for the shell in $SHELL.
func Detect() (RC, error) {
	shell := filepath.Base(os.Getenv("SHELL"))
	home, err := os.UserHomeDir()
	if err != nil {
		return RC{}, err
	}
	switch shell {
	case "zsh":
		dir := os.Getenv("ZDOTDIR")
		if dir == "" {
			dir = home
		}
		f := filepath.Join(dir, ".zshrc")
		return RC{Shell: shell, Files: []string{f}, Target: f}, nil
	case "bash":
		// Terminal apps on macOS start bash as a login shell, which reads
		// only the first of these that exists. Appending to that one keeps
		// a new ~/.bash_profile from hiding an existing ~/.profile.
		login := []string{".bash_profile", ".bash_login", ".profile"}
		r := RC{Shell: shell, Target: filepath.Join(home, login[0])}
		for _, name := range login {
			f := filepath.Join(home, name)
			if _, err := os.Stat(f); err == nil {
				r.Target = f
				break
			}
		}
		r.Files = []string{r.Target, filepath.Join(home, ".bashrc")}
		return r, nil
	default:
		return RC{}, fmt.Errorf("%w %q ($SHELL); hodor init supports zsh and bash", ErrUnsupportedShell, os.Getenv("SHELL"))
	}
}

// Installed returns the first startup file that already loads hodor.
func (r RC) Installed() (string, bool) {
	for _, f := range r.Files {
		data, err := os.ReadFile(f)
		if err == nil && strings.Contains(string(data), marker) {
			return f, true
		}
	}
	return "", false
}

// Install appends the hodor line to Target, creating the file if needed.
// It does nothing when a startup file already loads hodor.
func (r RC) Install() error {
	if _, ok := r.Installed(); ok {
		return nil
	}
	sep := ""
	if data, err := os.ReadFile(r.Target); err == nil && len(data) > 0 {
		sep = "\n"
		if data[len(data)-1] != '\n' {
			sep = "\n\n"
		}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(r.Target, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "%s# hodor shell integration (added by hodor)\n%s\n", sep, r.Line())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// Display shortens a path under the home directory to ~/...
func Display(path string) string {
	home, err := os.UserHomeDir()
	if err == nil && home != "" && strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~" + path[len(home):]
	}
	return path
}
