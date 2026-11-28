package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/sjoerdsantema/hodor/internal/creds"
	"github.com/sjoerdsantema/hodor/internal/shellenv"
	"github.com/sjoerdsantema/hodor/internal/ui"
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
		expiration := os.Getenv(shellenv.Expiration)
		now := time.Now()
		if msg := shellenv.ExpiryWarning(profile, expiration, now, creds.MinValidity); msg != "" {
			fmt.Fprintln(os.Stderr, themedExpiryWarning(msg, expiration, now))
		}
		return nil
	},
}

// themedExpiryWarning prefixes the plain shellenv warning with a theme phrase
// and colours it: amber while expiring, red once expired. The original text
// stays intact after the prefix.
func themedExpiryWarning(msg, expiration string, now time.Time) string {
	s := ui.Stderr()
	exp, err := time.Parse(time.RFC3339, expiration)
	if err == nil && !exp.After(now) {
		return s.Error("🔥 " + ui.Tagline(ui.EventExpired) + " · " + msg)
	}
	return s.Warn("❄ " + ui.Tagline(ui.EventExpiring) + " · " + msg)
}

func init() {
	rootCmd.AddCommand(expiryCheckCmd)
}
