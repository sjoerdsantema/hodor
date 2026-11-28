package picker

import (
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/sjoerdsantema/hodor/internal/ui"
)

// Selector is the marker in front of the highlighted profile. It is a
// single-width character, so the option column lines up in every terminal.
const Selector = "▸ "

// Theme returns the hodor picker theme, built on huh.ThemeBase() with the
// ui palette.
//
// huh styles are created with the lipgloss default renderer, so set it first
// (Pick uses ui.Renderer(os.Stderr)); when colour is off that renderer has
// the Ascii profile and the theme renders plain text.
func Theme() *huh.Theme {
	t := huh.ThemeBase()

	f := &t.Focused
	f.Base = f.Base.BorderForeground(ui.DoorWood)
	f.Card = f.Base
	f.Title = lipgloss.NewStyle().Foreground(ui.DoorWood).Bold(true)
	f.NoteTitle = f.Title
	f.Description = lipgloss.NewStyle().Foreground(ui.Ash)
	f.ErrorIndicator = f.ErrorIndicator.Foreground(ui.Weirwood)
	f.ErrorMessage = f.ErrorMessage.Foreground(ui.Weirwood)
	f.SelectSelector = lipgloss.NewStyle().Foreground(ui.DoorWood).SetString(Selector)
	f.MultiSelectSelector = f.SelectSelector
	f.NextIndicator = f.NextIndicator.Foreground(ui.DoorWood)
	f.PrevIndicator = f.PrevIndicator.Foreground(ui.DoorWood)
	f.Option = lipgloss.NewStyle()
	f.UnselectedOption = lipgloss.NewStyle()
	// The highlighted profile is shown inverted (Frost block, dark text) so
	// the row the cursor is on stands out while moving through the list.
	f.SelectedOption = lipgloss.NewStyle().Foreground(ui.Frost).Reverse(true)
	f.SelectedPrefix = f.SelectedPrefix.Foreground(ui.Frost)
	f.UnselectedPrefix = f.UnselectedPrefix.Foreground(ui.Ash)
	f.TextInput.Prompt = lipgloss.NewStyle().Foreground(ui.Frost)
	f.TextInput.Cursor = lipgloss.NewStyle().Foreground(ui.Frost)
	f.TextInput.Text = lipgloss.NewStyle()
	f.TextInput.Placeholder = lipgloss.NewStyle().Foreground(ui.Ash)
	f.FocusedButton = f.FocusedButton.Foreground(lipgloss.Color("0")).Background(ui.DoorWood)
	f.BlurredButton = f.BlurredButton.Foreground(ui.Ash).Background(lipgloss.NoColor{})

	// Blurred mirrors Focused, dimmed, without the left border.
	t.Blurred = t.Focused
	b := &t.Blurred
	b.Base = b.Base.BorderStyle(lipgloss.HiddenBorder())
	b.Card = b.Base
	b.Title = b.Title.Faint(true)
	b.NoteTitle = b.Title
	b.SelectSelector = b.SelectSelector.Faint(true)
	b.MultiSelectSelector = lipgloss.NewStyle().SetString("  ")
	b.SelectedOption = b.SelectedOption.Faint(true)
	b.NextIndicator = lipgloss.NewStyle()
	b.PrevIndicator = lipgloss.NewStyle()

	t.Help.ShortKey = lipgloss.NewStyle().Foreground(ui.Ash)
	t.Help.ShortDesc = lipgloss.NewStyle().Foreground(ui.Ash).Faint(true)
	t.Help.ShortSeparator = lipgloss.NewStyle().Foreground(ui.Ash).Faint(true)
	t.Help.FullKey = t.Help.ShortKey
	t.Help.FullDesc = t.Help.ShortDesc
	t.Help.FullSeparator = t.Help.ShortSeparator
	t.Help.Ellipsis = t.Help.ShortSeparator

	return t
}
