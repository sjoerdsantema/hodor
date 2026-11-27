package cmd

import (
	"fmt"
	"os"

	"github.com/sjoerdsantema/lieuwe/internal/buildinfo"
	"github.com/spf13/cobra"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the lieuwe version",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		_, err := fmt.Fprintf(os.Stdout, "lieuwe %s (%s, %s)\n", buildinfo.Version, buildinfo.Commit, buildinfo.Date)
		return err
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
