// Package picker shows an interactive, filterable profile list.
//
// The picker reads keys from /dev/tty and renders on stderr, never on stdout:
// the shell wrapper captures stdout with $(...) and evals it.
package picker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"golang.org/x/term"
)

// Height is the number of visible rows in the list.
const Height = 15

// Picker titles. TitleMatching and TitleNoMatch take the query (%q).
const (
	TitleDefault  = "Which door shall Hodor hold? (choose a profile)"
	TitleMatching = "Doors matching %q"
	TitleNoMatch  = "No door matches %q – Hodor? choose a profile"
	// Description is the dim hint line under the title.
	Description = "type to filter · enter to assume · esc to let go of the door"
)

// ErrCancelled is returned when the user aborts the picker (Ctrl-C or Esc).
var ErrCancelled = errors.New("cancelled")

// Available reports whether the picker can be shown: stderr must be a
// terminal and /dev/tty must be openable for keyboard input.
func Available() bool {
	if !term.IsTerminal(int(os.Stderr.Fd())) {
		return false
	}
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return false
	}
	tty.Close()
	return true
}

// Options configure Pick.
type Options struct {
	// Preselect is the profile name to highlight initially (e.g. the last
	// used profile). Ignored when it is not among the listed profiles.
	Preselect string
	// Recent lists recently used profile names, most recent first. Those
	// still among the profiles are shown first, marked "· recent"; the rest
	// follow in their given (alphabetical) order.
	Recent []string
	// Query narrows the list to profiles whose name, account id, account
	// name or role contains it (case-insensitive). When nothing matches,
	// all profiles are listed.
	Query string
}

// Pick lets the user choose one of profiles and returns its name.
func Pick(ctx context.Context, profiles []awsconfig.Profile, opts Options) (string, error) {
	if len(profiles) == 0 {
		return "", errors.New("no SSO profiles found in the AWS config file (run `hodor sync`)")
	}

	tty, err := os.Open("/dev/tty")
	if err != nil {
		return "", fmt.Errorf("open terminal: %w", err)
	}
	defer tty.Close()

	// lipgloss detects colour support on stdout by default, which is a pipe
	// under the shell wrapper. The ui renderer follows HODOR_COLOR, NO_COLOR
	// and the color setting; huh builds its styles with the default
	// renderer, so this must happen before Theme().
	lipgloss.SetDefaultRenderer(ui.Renderer(os.Stderr))

	recent, rest := awsconfig.SplitRecent(profiles, opts.Recent)
	isRecent := make(map[string]bool, len(recent))
	for _, p := range recent {
		isRecent[p.Name] = true
	}
	ordered := append(recent, rest...)

	title := TitleDefault
	list := ordered
	if q := strings.TrimSpace(opts.Query); q != "" {
		if m := filter(ordered, q); len(m) > 0 {
			list = m
			title = fmt.Sprintf(TitleMatching, q)
		} else {
			title = fmt.Sprintf(TitleNoMatch, q)
		}
	}

	chosen := list[0].Name
	options := make([]huh.Option[string], 0, len(list))
	for _, p := range list {
		text := label(p)
		if isRecent[p.Name] {
			text += " · recent"
		}
		o := huh.NewOption(text, p.Name)
		if p.Name == opts.Preselect {
			chosen = p.Name
			o = o.Selected(true)
		}
		options = append(options, o)
	}

	height := Height
	if len(options)+2 < height {
		height = len(options) + 2
	}
	// huh counts the description line in the field height; add it so the
	// number of visible rows stays the same.
	height++

	keymap := huh.NewDefaultKeyMap()
	keymap.Quit = key.NewBinding(key.WithKeys("ctrl+c", "esc"), key.WithHelp("esc", "cancel"))

	sel := huh.NewSelect[string]().
		Title(title).
		Description(Description).
		Options(options...).
		Filtering(true).
		Height(height).
		Value(&chosen)

	form := huh.NewForm(huh.NewGroup(sel)).
		WithInput(tty).
		WithOutput(os.Stderr).
		WithTheme(Theme()).
		WithKeyMap(keymap).
		WithShowHelp(true)

	if err := form.RunWithContext(ctx); err != nil {
		if errors.Is(err, huh.ErrUserAborted) || errors.Is(err, context.Canceled) {
			return "", ErrCancelled
		}
		return "", err
	}
	return chosen, nil
}

// label is the text shown (and filtered on) for a profile.
func label(p awsconfig.Profile) string {
	detail := p.AccountID
	if p.AccountName != "" {
		detail = p.AccountName + " " + p.AccountID
	}
	return fmt.Sprintf("%s  (%s / %s)", p.Name, detail, p.RoleName)
}

func filter(profiles []awsconfig.Profile, q string) []awsconfig.Profile {
	q = strings.ToLower(q)
	var out []awsconfig.Profile
	for _, p := range profiles {
		hay := strings.ToLower(strings.Join([]string{p.Name, p.AccountID, p.AccountName, p.RoleName}, " "))
		if strings.Contains(hay, q) {
			out = append(out, p)
		}
	}
	return out
}
