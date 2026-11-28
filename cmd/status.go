package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/creds"
	"github.com/sjoerdsantema/hodor/internal/paths"
	"github.com/sjoerdsantema/hodor/internal/status"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"github.com/spf13/cobra"
)

var (
	statusPrompt bool
	statusJSON   bool
)

var statusCmd = &cobra.Command{
	Use:     "status",
	Aliases: []string{"whoami"},
	Short:   "Show the hodor profile active in this shell and how long its credentials last",
	Long: `Show the profile that hodor exported into this shell, its account, role
and region, and how long the credentials remain valid. Only the environment is
read (plus the AWS config for account and role); no network calls are made.

--prompt prints a compact segment without a trailing newline, such as
"acme-dev/AdminAccess-111111111111|37m" or "...|expired", and nothing at all
when no profile is active. It does not load the AWS config, so it is fast
enough for a shell prompt. For zsh, add to ~/.zshrc:

  setopt PROMPT_SUBST; RPROMPT='$(hodor status --prompt)'

Exit status: 1 when no profile is active (0 with --prompt).`,
	Args: cobra.NoArgs,
	RunE: runStatus,
}

func init() {
	f := statusCmd.Flags()
	f.BoolVar(&statusPrompt, "prompt", false, "print a compact single-line segment for the shell prompt")
	f.BoolVar(&statusJSON, "json", false, "print the status as JSON")
	statusCmd.MarkFlagsMutuallyExclusive("prompt", "json")
	rootCmd.AddCommand(statusCmd)
}

func runStatus(cmd *cobra.Command, args []string) error {
	now := time.Now()
	info := status.FromEnv(os.Getenv)

	if statusPrompt {
		_, err := fmt.Fprint(os.Stdout, status.Prompt(info, now))
		return err
	}

	if info.Active() {
		// Enrichment only: a missing or broken config must not fail status.
		if profiles, err := awsconfig.Load(paths.AWSConfigFile()); err == nil {
			if p, ok := awsconfig.Lookup(profiles, info.Profile); ok {
				info.AccountID, info.AccountName, info.RoleName = p.AccountID, p.AccountName, p.RoleName
			}
		}
	}

	if statusJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(status.ToJSON(info, now)); err != nil {
			return err
		}
	} else if info.Active() {
		// Human-only stdout: coloured only when stdout is a TTY or forced.
		fmt.Fprint(os.Stdout, status.Human(info, now, ui.Stdout(), creds.MinValidity))
	} else {
		fmt.Fprintln(os.Stderr, ui.Warn("no active hodor profile")+ui.Wink(ui.EventIdle))
	}

	if !info.Active() {
		cmd.SilenceErrors = true
		return errSilent
	}
	return nil
}
