// Package cmd contains the cobra commands of the lieuwe CLI.
package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:          "lieuwe",
	Short:        "Assume AWS IAM Identity Center (SSO) roles",
	SilenceUsage: true,
}

func init() {
	// Human-facing output (help, errors) goes to stderr; stdout is reserved
	// for machine-consumable output such as shell exports and JSON.
	rootCmd.SetOut(os.Stderr)
	rootCmd.SetErr(os.Stderr)
}

// Execute runs the root command and exits non-zero on error.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
