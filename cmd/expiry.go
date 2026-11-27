package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/sjoerdsantema/lieuwe/internal/creds"
	"github.com/sjoerdsantema/lieuwe/internal/shellenv"
	"github.com/spf13/cobra"
)

// expiryCheckCmd is called by the shell wrapper on every invocation. It must
// stay fast: no config load, no network, nothing on stdout.
var expiryCheckCmd = &cobra.Command{
	Use:    "__expiry-check",
	Short:  "Warn on stderr when the exported credentials (almost) expired",
	Hidden: true,
	Args:   cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		profile := os.Getenv(shellenv.ActiveProfile)
		if profile == "" {
			profile = os.Getenv(shellenv.Profile)
		}
		if msg := shellenv.ExpiryWarning(profile, os.Getenv(shellenv.Expiration), time.Now(), creds.MinValidity); msg != "" {
			fmt.Fprintln(os.Stderr, msg)
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(expiryCheckCmd)
}
