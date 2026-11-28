package cmd

import (
	"fmt"
	"os"

	"github.com/charmbracelet/lipgloss"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"github.com/spf13/cobra"
)

// paletteCmd previews the internal/ui palette and styles on stderr.
var paletteCmd = &cobra.Command{
	Use:    "__palette",
	Short:  "Preview the colour palette and styles on stderr",
	Hidden: true,
	Args:   cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		s := ui.Stderr()
		colours := []struct {
			name   string
			colour lipgloss.AdaptiveColor
			sample string
		}{
			{"DoorWood", ui.DoorWood, s.Prefix() + " Hold the door!"},
			{"Frost", ui.Frost, s.Info("Beyond the Wall, it is always winter.")},
			{"Greenseer", ui.Greenseer, s.Success("Bran has seen it: the door holds.")},
			{"Torch", ui.Torch, s.Warn("Winter is coming…")},
			{"Weirwood", ui.Weirwood, s.Error("The White Walkers broke through.")},
			{"Ash", ui.Ash, s.Dim("a raven, long gone")},
		}
		w := os.Stderr
		fmt.Fprintf(w, "%s colour mode: %s\n", s.Prefix(), ui.CurrentMode())
		for _, c := range colours {
			fmt.Fprintf(w, "%s %-10s %s\n", s.Swatch(c.colour), c.name, c.sample)
		}
		styles := []struct{ name, sample string }{
			{"Prefix", s.Prefix()},
			{"Success", s.Success("Hodor!")},
			{"Warn", s.Warn("Hodor?")},
			{"Error", s.Error("HODOR!")},
			{"Info", s.Info("Hodor.")},
			{"Dim", s.Dim("hodor…")},
			{"Bold", s.Bold("Hodor")},
			{"Profile", s.Profile("winterfell-dev/ReadOnly-111111111111")},
			{"Code", s.Code("hodor login")},
		}
		for _, st := range styles {
			fmt.Fprintf(w, "  %-10s %s\n", st.name, st.sample)
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(paletteCmd)
}
