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
	// Explicitly requested help (--help, `lieuwe help`) goes to stdout so it
	// can be piped to grep/less. Errors and usage-on-error go to stderr;
	// stdout is otherwise reserved for machine-consumable output.
	rootCmd.SetOut(os.Stdout)
	rootCmd.SetErr(os.Stderr)
}

// Execute runs the root command and exits non-zero on error.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
