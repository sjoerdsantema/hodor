// Package picker shows an interactive, filterable profile (or other) list.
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

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"golang.org/x/term"
)

// The list shows as many rows as fit in the terminal, but at least minRows.
const (
	// defaultRows is used when the terminal size is unknown.
	defaultRows = 15
	minRows     = 3
	// chromeRows is the number of lines View prints besides the list rows:
	// title, description, filter, "↑ more", "↓ more" and the trailing newline.
	chromeRows = 6
)

// Picker titles. TitleMatching and TitleNoMatch take the query (%q).
const (
	TitleDefault  = "Which door shall Hodor hold? (choose a profile)"
	TitleMatching = "Doors matching %q"
	TitleNoMatch  = "No door matches %q – Hodor? choose a profile"
	// Description is the dim hint line under the title.
	Description = "type to filter · ↑/↓ to move · enter to assume · esc to let go of the door"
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
		return "", errors.New("no SSO profiles found in the AWS config file (run `hodor setup` or `hodor sync`)")
	}

	tty, err := os.Open("/dev/tty")
	if err != nil {
		return "", fmt.Errorf("open terminal: %w", err)
	}
	defer tty.Close()

	// lipgloss detects colour support on stdout by default, which is a pipe
	// under the shell wrapper. The ui renderer follows HODOR_COLOR, NO_COLOR
	// and the color setting; set it before building the styles.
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

	items := make([]item, len(list))
	for i, p := range list {
		items[i] = item{name: p.Name, label: label(p), recent: isRecent[p.Name]}
	}
	return run(ctx, tty, newModel(title, Description, items, opts.Preselect))
}

// Item is one row for Choose: Label is shown and filtered on, Name is
// returned when it is chosen.
type Item struct {
	Name  string
	Label string
}

// Choose lets the user pick one of items from a filterable list with the
// given title and hint line, and returns the chosen Name. It renders like
// Pick and returns ErrCancelled on Esc or Ctrl-C.
func Choose(ctx context.Context, title, description string, items []Item) (string, error) {
	if len(items) == 0 {
		return "", errors.New("nothing to choose from")
	}
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return "", fmt.Errorf("open terminal: %w", err)
	}
	defer tty.Close()
	lipgloss.SetDefaultRenderer(ui.Renderer(os.Stderr))
	rows := make([]item, len(items))
	for i, it := range items {
		rows[i] = item{name: it.Name, label: it.Label}
	}
	return run(ctx, tty, newModel(title, description, rows, ""))
}

// run shows m on stderr, reading keys from tty, and returns the chosen name.
func run(ctx context.Context, tty *os.File, m model) (string, error) {
	if w, h, err := term.GetSize(int(os.Stderr.Fd())); err == nil {
		m.width = w
		m.fitHeight(h)
		m.centerCursor()
	}
	prog := tea.NewProgram(m,
		tea.WithInput(tty),
		tea.WithOutput(os.Stderr),
		tea.WithContext(ctx),
	)
	final, err := prog.Run()
	if err != nil {
		if errors.Is(err, tea.ErrProgramKilled) || errors.Is(err, context.Canceled) {
			return "", ErrCancelled
		}
		return "", err
	}
	fm := final.(model)
	if fm.cancelled || fm.chosen == "" {
		return "", ErrCancelled
	}
	return fm.chosen, nil
}

// item is one row in the picker.
type item struct {
	name   string // profile name, returned on enter
	label  string // text shown and filtered on
	recent bool
}

type model struct {
	st     styles
	title  string
	desc   string
	items  []item
	shown  []int // indexes into items that match the filter
	query  []rune
	cursor int // index into shown
	offset int // first visible index into shown
	height int // visible rows
	width  int

	chosen    string
	cancelled bool
}

func newModel(title, desc string, items []item, preselect string) model {
	m := model{
		st:     newStyles(),
		title:  title,
		desc:   desc,
		items:  items,
		height: min(defaultRows, len(items)),
	}
	m.refilter()
	for i, idx := range m.shown {
		if items[idx].name == preselect {
			m.cursor = i
			break
		}
	}
	m.centerCursor()
	return m
}

// fitHeight sizes the list to a terminal of termRows lines.
func (m *model) fitHeight(termRows int) {
	if termRows <= 0 {
		return
	}
	m.height = min(max(minRows, termRows-chromeRows), len(m.items))
	m.scrollToCursor()
}

// centerCursor puts the highlighted row in the middle of the window, not
// pinned to an edge, so its neighbours are visible too.
func (m *model) centerCursor() {
	m.offset = clamp(m.cursor-m.height/2, 0, max(0, len(m.shown)-m.height))
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.fitHeight(msg.Height)
		return m, nil
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC, tea.KeyEsc:
			m.cancelled = true
			return m, tea.Quit
		case tea.KeyEnter:
			if len(m.shown) == 0 {
				return m, nil
			}
			m.chosen = m.items[m.shown[m.cursor]].name
			return m, tea.Quit
		case tea.KeyUp, tea.KeyCtrlP, tea.KeyShiftTab:
			m.move(-1, true)
		case tea.KeyDown, tea.KeyCtrlN, tea.KeyTab:
			m.move(1, true)
		case tea.KeyPgUp:
			m.move(-m.height, false)
		case tea.KeyPgDown:
			m.move(m.height, false)
		case tea.KeyHome:
			m.move(-len(m.shown), false)
		case tea.KeyEnd:
			m.move(len(m.shown), false)
		case tea.KeyBackspace:
			if len(m.query) > 0 {
				m.query = m.query[:len(m.query)-1]
				m.refilter()
			}
		case tea.KeyCtrlU:
			m.query = nil
			m.refilter()
		case tea.KeyCtrlW:
			q := strings.TrimRight(string(m.query), " ")
			if i := strings.LastIndex(q, " "); i >= 0 {
				m.query = []rune(q[:i+1])
			} else {
				m.query = nil
			}
			m.refilter()
		case tea.KeyRunes, tea.KeySpace:
			if msg.Paste {
				m.query = append(m.query, []rune(strings.ReplaceAll(string(msg.Runes), "\n", ""))...)
			} else {
				m.query = append(m.query, msg.Runes...)
			}
			m.refilter()
		}
	}
	return m, nil
}

// move shifts the cursor by delta. With wrap, moving past either end jumps
// to the other end; otherwise the cursor stops there. The window scrolls
// only when the cursor would leave it, so the highlight travels freely
// through the visible rows.
func (m *model) move(delta int, wrap bool) {
	n := len(m.shown)
	if n == 0 {
		return
	}
	c := m.cursor + delta
	switch {
	case wrap && c < 0:
		c = n - 1
	case wrap && c >= n:
		c = 0
	default:
		c = clamp(c, 0, n-1)
	}
	m.cursor = c
	m.scrollToCursor()
}

func (m *model) scrollToCursor() {
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+m.height {
		m.offset = m.cursor - m.height + 1
	}
	m.offset = clamp(m.offset, 0, max(0, len(m.shown)-m.height))
}

// refilter recomputes the visible items for the current query, keeping the
// highlighted profile under the cursor when it still matches.
func (m *model) refilter() {
	var current = -1
	if m.cursor < len(m.shown) {
		current = m.shown[m.cursor]
	}
	q := strings.ToLower(string(m.query))
	m.shown = m.shown[:0]
	for i, it := range m.items {
		if q == "" || strings.Contains(strings.ToLower(it.label), q) {
			m.shown = append(m.shown, i)
		}
	}
	m.cursor = 0
	for i, idx := range m.shown {
		if idx == current {
			m.cursor = i
			break
		}
	}
	m.scrollToCursor()
}

func (m model) View() string {
	if m.chosen != "" || m.cancelled {
		return ""
	}
	st := m.st
	// Width available inside the frame (left bar + padding).
	inner := 0
	if m.width > 0 {
		inner = max(10, m.width-st.frame.GetHorizontalFrameSize()-1)
	}
	fit := func(s string) string {
		if inner > 0 {
			return ansi.Truncate(s, inner, "…")
		}
		return s
	}

	var b strings.Builder
	b.WriteString(fit(st.title.Render(m.title)) + "\n")
	b.WriteString(fit(st.description.Render(m.desc)) + "\n")

	// Filter line: prompt, query (or placeholder) and the match count.
	line := st.prompt.Render(FilterPrompt)
	if len(m.query) == 0 {
		line += st.cursor.Render(" ") + st.placeholder.Render(FilterPlaceholder)
	} else {
		line += st.filter.Render(string(m.query)) + st.cursor.Render(" ")
	}
	count := st.count.Render(fmt.Sprintf("%d/%d", len(m.shown), len(m.items)))
	if inner > 0 {
		gap := inner - lipgloss.Width(line) - lipgloss.Width(count)
		line += strings.Repeat(" ", max(2, gap))
	} else {
		line += "  "
	}
	b.WriteString(fit(line+count) + "\n")

	// "↑ n more" / "↓ n more" lines are always present (blank when there is
	// nothing to scroll to) so the picker keeps its height while scrolling.
	above := m.offset
	below := len(m.shown) - m.offset - m.height
	b.WriteString(m.moreLine("↑", above) + "\n")

	if len(m.shown) == 0 {
		b.WriteString("  " + st.empty.Render("no door matches – backspace to widen the search") + "\n")
		for i := 1; i < m.height; i++ {
			b.WriteString("\n")
		}
	} else {
		cursorW := lipgloss.Width(Selector)
		for i := m.offset; i < m.offset+m.height; i++ {
			if i >= len(m.shown) {
				b.WriteString("\n")
				continue
			}
			it := m.items[m.shown[i]]
			text := it.label
			if inner > 0 {
				text = ansi.Truncate(text, max(1, inner-cursorW-len(" · recent")), "…")
			}
			var row string
			if i == m.cursor {
				if it.recent {
					text += " · recent"
				}
				row = st.selector.Render(Selector) + st.selected.Render(text)
			} else {
				row = strings.Repeat(" ", cursorW) + st.option.Render(text)
				if it.recent {
					row += st.recent.Render(" · recent")
				}
			}
			b.WriteString(fit(row) + "\n")
		}
	}
	b.WriteString(m.moreLine("↓", below))

	return st.frame.Render(b.String()) + "\n"
}

func (m model) moreLine(arrow string, n int) string {
	if n <= 0 {
		return ""
	}
	return "  " + m.st.more.Render(fmt.Sprintf("%s %d more", arrow, n))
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

func clamp(v, lo, hi int) int {
	return max(lo, min(v, hi))
}
