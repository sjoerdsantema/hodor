// Package ui owns hodor's colour palette, its styles and the rules for when
// colour is on or off.
//
// Colour never goes to a stream that is not a terminal unless the user asked
// for it (HODOR_COLOR=always). Stdout under the shell wrapper is a pipe that
// gets eval'd, so in auto mode it is never coloured.
package ui

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"golang.org/x/term"
)

// Mode says when hodor uses colour.
type Mode int

const (
	// Auto colours a stream only when it is a terminal.
	Auto Mode = iota
	// Always colours every stream, even pipes and files.
	Always
	// Never disables colour everywhere.
	Never
)

// EnvColor is the environment variable that overrides every other colour
// preference.
const EnvColor = "HODOR_COLOR"

// ModeNames lists the accepted mode strings in display order.
var ModeNames = []string{"auto", "always", "never"}

// String returns the mode name.
func (m Mode) String() string {
	switch m {
	case Always:
		return "always"
	case Never:
		return "never"
	default:
		return "auto"
	}
}

// ParseMode parses auto, always or never (case-insensitive, surrounding
// whitespace ignored).
func ParseMode(s string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "auto":
		return Auto, nil
	case "always":
		return Always, nil
	case "never":
		return Never, nil
	}
	return Auto, fmt.Errorf("invalid colour mode %q (want %s)", s, strings.Join(ModeNames, ", "))
}

// ModeFromEnv returns the mode the environment asks for and whether the
// environment set it explicitly. HODOR_COLOR=auto|always|never wins; an
// invalid value counts as auto (and is not explicit). Otherwise a non-empty
// NO_COLOR (no-color.org, explicit) or TERM=dumb (not explicit) means never.
// Anything else is auto.
func ModeFromEnv() (Mode, bool) {
	if v := os.Getenv(EnvColor); v != "" {
		if m, err := ParseMode(v); err == nil {
			return m, true
		}
		return Auto, false
	}
	if os.Getenv("NO_COLOR") != "" {
		return Never, true
	}
	if os.Getenv("TERM") == "dumb" {
		// Not a user choice, so a colour setting may still override it.
		return Never, false
	}
	return Auto, false
}

var (
	mu        sync.Mutex
	mode      Mode
	explicit  bool
	renderers = map[*os.File]*lipgloss.Renderer{}
)

func init() {
	mode, explicit = ModeFromEnv()
}

// SetMode sets the colour mode, for example from the user's settings file.
// It is ignored when the environment set the mode explicitly, so HODOR_COLOR
// and NO_COLOR keep beating a setting.
func SetMode(m Mode) {
	mu.Lock()
	defer mu.Unlock()
	if explicit || m == mode {
		return
	}
	mode = m
	renderers = map[*os.File]*lipgloss.Renderer{}
}

// CurrentMode returns the active colour mode.
func CurrentMode() Mode {
	mu.Lock()
	defer mu.Unlock()
	return mode
}

// ExplicitFromEnv reports whether the environment fixed the colour mode.
func ExplicitFromEnv() bool {
	mu.Lock()
	defer mu.Unlock()
	return explicit
}

// Enabled reports whether output written to f should be coloured.
func Enabled(f *os.File) bool {
	switch CurrentMode() {
	case Always:
		return true
	case Never:
		return false
	}
	return f != nil && term.IsTerminal(int(f.Fd()))
}

// Renderer returns the lipgloss renderer for f, cached per file. Its colour
// profile is Ascii (no escapes) when colour is off for f, and at least
// ANSI256 under HODOR_COLOR=always even when f is not a terminal.
func Renderer(f *os.File) *lipgloss.Renderer {
	on := Enabled(f)
	mu.Lock()
	defer mu.Unlock()
	if r, ok := renderers[f]; ok {
		return r
	}
	r := lipgloss.NewRenderer(f)
	switch {
	case !on:
		r.SetColorProfile(termenv.Ascii)
	case mode == Always:
		if p := r.ColorProfile(); p == termenv.Ascii || p == termenv.ANSI {
			r.SetColorProfile(termenv.ANSI256)
		}
		if !term.IsTerminal(int(f.Fd())) {
			// Do not query a pipe for its background colour.
			r.SetHasDarkBackground(true)
		}
	}
	renderers[f] = r
	return r
}

// The palette. Each colour has a light-background and a dark-background
// variant; lipgloss picks one from the terminal background.
var (
	// DoorWood is the warm brown of the door Hodor held: the brand colour,
	// used for the `hodor:` prefix.
	DoorWood = lipgloss.AdaptiveColor{Light: "#7A4A1E", Dark: "#C8894A"}
	// Frost is the ice blue of the Wall: profile names and informational text.
	Frost = lipgloss.AdaptiveColor{Light: "#1F6F9F", Dark: "#7FD3F7"}
	// Greenseer is the green of Bran's visions: success.
	Greenseer = lipgloss.AdaptiveColor{Light: "#2E7D32", Dark: "#7BD88F"}
	// Torch is the amber of a Winterfell torch: warnings.
	Torch = lipgloss.AdaptiveColor{Light: "#B26A00", Dark: "#FFB347"}
	// Weirwood is the red of the weirwood leaves: errors.
	Weirwood = lipgloss.AdaptiveColor{Light: "#B71C1C", Dark: "#FF6B6B"}
	// Ash is the grey of a dead fire: dim, secondary text.
	Ash = lipgloss.AdaptiveColor{Light: "#6B6B6B", Dark: "#9E9E9E"}
)

// Styles renders text for one output stream.
type Styles struct {
	r *lipgloss.Renderer
}

// For returns the styles bound to f.
func For(f *os.File) Styles { return Styles{r: Renderer(f)} }

// Stderr returns the styles for human messages on stderr.
func Stderr() Styles { return For(os.Stderr) }

// Stdout returns the styles for human-only stdout (help, tables). Never use
// them for stdout the shell wrapper evals or for machine output.
func Stdout() Styles { return For(os.Stdout) }

func (s Styles) render(st lipgloss.Style, text string) string {
	if s.r.ColorProfile() == termenv.Ascii {
		return text
	}
	return st.Render(text)
}

func (s Styles) fg(c lipgloss.TerminalColor) lipgloss.Style {
	return s.r.NewStyle().Foreground(c)
}

// Prefix renders `hodor:` in bold DoorWood.
func (s Styles) Prefix() string { return s.render(s.fg(DoorWood).Bold(true), "hodor:") }

// Heading renders a section heading (help output) in bold DoorWood.
func (s Styles) Heading(text string) string { return s.render(s.fg(DoorWood).Bold(true), text) }

// Success renders text in Greenseer.
func (s Styles) Success(text string) string { return s.render(s.fg(Greenseer), text) }

// Warn renders text in Torch.
func (s Styles) Warn(text string) string { return s.render(s.fg(Torch), text) }

// Error renders text in bold Weirwood.
func (s Styles) Error(text string) string { return s.render(s.fg(Weirwood).Bold(true), text) }

// Info renders text in Frost.
func (s Styles) Info(text string) string { return s.render(s.fg(Frost), text) }

// Dim renders text in Ash.
func (s Styles) Dim(text string) string { return s.render(s.fg(Ash), text) }

// Bold renders text in bold.
func (s Styles) Bold(text string) string { return s.render(s.r.NewStyle().Bold(true), text) }

// Profile renders a profile name in bold Frost.
func (s Styles) Profile(text string) string { return s.render(s.fg(Frost).Bold(true), text) }

// Code renders a command or snippet the user can copy, in DoorWood.
func (s Styles) Code(text string) string { return s.render(s.fg(DoorWood), text) }

// Title renders a box or screen title in bold DoorWood.
func (s Styles) Title(text string) string { return s.render(s.fg(DoorWood).Bold(true), text) }

// BigCode renders a code the user has to type (device codes) in bold Frost.
func (s Styles) BigCode(text string) string { return s.render(s.fg(Frost).Bold(true), text) }

// Link renders a URL in underlined Frost.
func (s Styles) Link(text string) string { return s.render(s.fg(Frost).Underline(true), text) }

// Box draws content in a rounded border (DoorWood when colour is on) with
// one cell of padding. Lines are never wrapped, so long URLs stay copyable.
// With colour off the border uses the same characters but no escapes.
func (s Styles) Box(content string) string {
	st := s.r.NewStyle().Border(lipgloss.RoundedBorder()).Padding(1)
	if s.r.ColorProfile() != termenv.Ascii {
		st = st.BorderForeground(DoorWood)
	}
	return st.Render(content)
}

// Swatch renders a full block in colour c.
func (s Styles) Swatch(c lipgloss.TerminalColor) string { return s.render(s.fg(c), "█") }

// Stderr shortcuts.

// Prefix renders `hodor:` for stderr.
func Prefix() string { return Stderr().Prefix() }

// Success renders text for stderr in Greenseer.
func Success(s string) string { return Stderr().Success(s) }

// Warn renders text for stderr in Torch.
func Warn(s string) string { return Stderr().Warn(s) }

// Error renders text for stderr in bold Weirwood.
func Error(s string) string { return Stderr().Error(s) }

// Info renders text for stderr in Frost.
func Info(s string) string { return Stderr().Info(s) }

// Dim renders text for stderr in Ash.
func Dim(s string) string { return Stderr().Dim(s) }

// Bold renders text for stderr in bold.
func Bold(s string) string { return Stderr().Bold(s) }

// Profile renders a profile name for stderr in bold Frost.
func Profile(s string) string { return Stderr().Profile(s) }

// Code renders a copyable command for stderr in DoorWood.
func Code(s string) string { return Stderr().Code(s) }
