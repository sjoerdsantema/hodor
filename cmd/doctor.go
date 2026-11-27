package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/sjoerdsantema/lieuwe/internal/doctor"
	"github.com/spf13/cobra"
)

var doctorJSON bool

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Check the lieuwe installation, AWS config, shell wrapper and SSO sessions",
	Long: `Check the lieuwe setup and print what to fix: the binary on PATH, the AWS
config and its SSO profiles and sessions, the shell wrapper line in your rc
file, cached SSO tokens, permissions of the files under ~/.lieuwe, and
whether the (optional) AWS CLI is installed.

Only local files are read: no network calls are made and no login is
started. Token contents are never printed.

Output is one line per check on stderr (✓ ok, ! warning, ✗ failure) with a
"fix:" hint where needed. --json prints {"checks":[...],"ok":bool} to stdout.

Exit status: 1 when any check fails; warnings do not fail.`,
	Args: cobra.NoArgs,
	RunE: runDoctor,
}

func init() {
	doctorCmd.Flags().BoolVar(&doctorJSON, "json", false, "print the checks as JSON on stdout")
	rootCmd.AddCommand(doctorCmd)
}

func runDoctor(cmd *cobra.Command, args []string) error {
	checks := doctor.Run()
	failed := doctor.Failed(checks)

	if doctorJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		out := struct {
			Checks []doctor.Check `json:"checks"`
			OK     bool           `json:"ok"`
		}{checks, !failed}
		if err := enc.Encode(out); err != nil {
			return err
		}
	} else {
		for _, c := range checks {
			fmt.Fprintf(os.Stderr, "%s %s: %s\n", symbol(c.Status), c.Name, c.Message)
			if c.Fix != "" {
				fmt.Fprintf(os.Stderr, "  fix: %s\n", c.Fix)
			}
		}
	}

	if failed {
		cmd.SilenceErrors = true
		return errSilent
	}
	return nil
}

func symbol(s doctor.Status) string {
	switch s {
	case doctor.OK:
		return "✓"
	case doctor.Warn:
		return "!"
	default:
		return "✗"
	}
}
