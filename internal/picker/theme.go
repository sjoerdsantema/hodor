package picker

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/sjoerdsantema/hodor/internal/ui"
)

// Selector is the marker in front of the highlighted profile. It is a
// single-width character, so the option column lines up in every terminal.
const Selector = "▸ "

// FilterPrompt is shown in front of the filter text.
const FilterPrompt = "› "

// FilterPlaceholder is shown dimmed on the filter line while it is empty.
const FilterPlaceholder = "search by profile, account or role"

// styles holds the picker's lipgloss styles. Build it with newStyles after
// the default renderer is set (Pick uses ui.Renderer(os.Stderr)); when colour
// is off that renderer has the Ascii profile and everything renders plain.
type styles struct {
	frame       lipgloss.Style
	title       lipgloss.Style
	description lipgloss.Style
	prompt      lipgloss.Style
	filter      lipgloss.Style
	cursor      lipgloss.Style
	placeholder lipgloss.Style
	count       lipgloss.Style
	selector    lipgloss.Style
	selected    lipgloss.Style
	option      lipgloss.Style
	recent      lipgloss.Style
	more        lipgloss.Style
	empty       lipgloss.Style
}

func newStyles() styles {
	return styles{
		// A DoorWood bar down the left side, as the huh theme had.
		frame: lipgloss.NewStyle().
			Border(lipgloss.ThickBorder(), false, false, false, true).
			BorderForeground(ui.DoorWood).
			PaddingLeft(1),
		title:       lipgloss.NewStyle().Foreground(ui.DoorWood).Bold(true),
		description: lipgloss.NewStyle().Foreground(ui.Ash),
		prompt:      lipgloss.NewStyle().Foreground(ui.Frost).Bold(true),
		filter:      lipgloss.NewStyle(),
		cursor:      lipgloss.NewStyle().Foreground(ui.Frost).Reverse(true),
		placeholder: lipgloss.NewStyle().Foreground(ui.Ash).Faint(true),
		count:       lipgloss.NewStyle().Foreground(ui.Ash),
		selector:    lipgloss.NewStyle().Foreground(ui.DoorWood),
		// The highlighted profile is shown inverted (Frost block, dark text)
		// so the row the cursor is on stands out while moving through the list.
		selected: lipgloss.NewStyle().Foreground(ui.Frost).Reverse(true),
		option:   lipgloss.NewStyle(),
		recent:   lipgloss.NewStyle().Foreground(ui.Ash),
		more:     lipgloss.NewStyle().Foreground(ui.Ash).Faint(true),
		empty:    lipgloss.NewStyle().Foreground(ui.Ash).Italic(true),
	}
}
