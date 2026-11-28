package cmd

import (
	"fmt"
	"os"

	"github.com/sjoerdsantema/hodor/internal/buildinfo"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"github.com/spf13/cobra"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the hodor version",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		// The banner is decoration only: stderr, and only when it is
		// coloured. Stdout stays the single line scripts parse.
		if ui.Enabled(os.Stderr) {
			fmt.Fprint(os.Stderr, ui.Stderr().Banner())
		}
		_, err := fmt.Fprintf(os.Stdout, "hodor %s (%s, %s)\n", buildinfo.Version, buildinfo.Commit, buildinfo.Date)
		return err
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
