package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/sjoerdsantema/lieuwe/internal/awsconfig"
	"github.com/sjoerdsantema/lieuwe/internal/paths"
	"github.com/sjoerdsantema/lieuwe/internal/settings"
	"github.com/sjoerdsantema/lieuwe/internal/ssotoken"
	ssosync "github.com/sjoerdsantema/lieuwe/internal/sync"
	"github.com/spf13/cobra"
)

var (
	syncSession string
	syncRegion  string
	syncDryRun  bool
	syncPrune   bool
	syncAdopt   bool
)

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Generate profiles for every account and role in the SSO portal",
	Long: `Discover every AWS account and role you can access through an sso-session
and write a profile for each one into the AWS config file.

Profiles are named <accountName>/<roleName>-<accountId>, reference the
sso-session and are written between the lines
  ` + ssosync.BeginMarker + `
  ` + ssosync.EndMarker + `
Only that block is rewritten. A role already covered by a hand-written
profile (same account id, role name and sso-session or start URL) is skipped
and reported. Before writing, the config file is backed up to
<config>.lieuwe-backup-<timestamp>.

Requires a valid SSO token: run ` + "`lieuwe login`" + ` first.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		configPath := paths.AWSConfigFile()
		sess, err := syncTarget(configPath)
		if err != nil {
			return err
		}
		region := settings.SyncRegion(syncRegion, sess, loadSettings())

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()

		tok, err := ssotoken.GetValidTokenFor(ctx, ssotoken.TargetForSession(sess))
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Listing accounts and roles for sso-session %s...\n", sess.Name)
		roles, err := ssosync.FetchRoles(ctx, sess.SSORegion, tok.AccessToken)
		if err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("sync cancelled")
			}
			return err
		}

		existing, err := os.ReadFile(configPath)
		if err != nil {
			return fmt.Errorf("reading AWS config file: %w", err)
		}
		out, rep, err := ssosync.RenderManagedBlock(existing, ssosync.DesiredProfiles(roles, sess, region), ssosync.RenderOptions{
			Session: sess.Name,
			Prune:   syncPrune,
			Adopt:   syncAdopt,
		})
		if err != nil {
			return err
		}

		printSyncReport(os.Stderr, len(roles), rep)
		switch {
		case syncDryRun:
			fmt.Fprintln(os.Stderr, "Dry run: nothing written.")
			return nil
		case !rep.Changed:
			fmt.Fprintf(os.Stderr, "%s is up to date.\n", configPath)
			return nil
		}
		backup, err := ssosync.WriteConfig(configPath, out)
		if err != nil {
			return err
		}
		if backup != "" {
			fmt.Fprintf(os.Stderr, "Backup: %s\n", backup)
		}
		fmt.Fprintf(os.Stderr, "Updated %s\n", configPath)
		return nil
	},
}

// syncTarget picks the sso-session to sync: --session, else the
// default_sso_session setting, else the only one.
func syncTarget(configPath string) (awsconfig.Session, error) {
	sessions, err := awsconfig.LoadSessions(configPath)
	if err != nil {
		return awsconfig.Session{}, err
	}
	if syncSession != "" || defaultSession() != "" {
		return pickSession(configPath, sessions, syncSession)
	}
	switch len(sessions) {
	case 0:
		return awsconfig.Session{}, fmt.Errorf("no [sso-session NAME] section in %s; lieuwe sync needs one to reference from generated profiles", configPath)
	case 1:
		return sessions[0], nil
	}
	return awsconfig.Session{}, fmt.Errorf("multiple sso-sessions in %s; choose one with --session%s", configPath, sessionList(sessions))
}

func printSyncReport(w io.Writer, roles int, rep ssosync.Report) {
	fmt.Fprintf(w, "%d roles found: %d added, %d updated, %d unchanged, %d removed, %d covered, %d adopted, %d skipped (name clash)\n",
		roles, len(rep.Added), len(rep.Updated), len(rep.Unchanged), len(rep.Removed), len(rep.Covered), len(rep.Adopted), len(rep.Clashes))
	list := func(label string, names []string) {
		for _, n := range names {
			fmt.Fprintf(w, "  %s %s\n", label, n)
		}
	}
	list("+", rep.Added)
	list("~", rep.Updated)
	list("-", rep.Removed)
	for _, c := range rep.Covered {
		fmt.Fprintf(w, "  = %s covered by %s\n", c.Name, c.By)
	}
	for _, a := range rep.Adopted {
		fmt.Fprintf(w, "  > %s -> %s\n", a.Old, a.New)
	}
	for _, c := range rep.Clashes {
		fmt.Fprintf(w, "  ! %s skipped: %s\n", c.Name, c.Reason)
	}
	if len(rep.Stale) > 0 {
		fmt.Fprintf(w, "%d managed profiles are no longer returned by SSO (kept; use --prune to remove): %s\n",
			len(rep.Stale), strings.Join(rep.Stale, ", "))
	}
	for _, r := range rep.References {
		fmt.Fprintf(w, "warning: source_profile of %s; update it to the new name\n", r)
	}
}

func init() {
	syncCmd.Flags().StringVar(&syncSession, "session", "", "name of the [sso-session NAME] to sync (default: the default_sso_session setting, else the only one)")
	syncCmd.Flags().StringVarP(&syncRegion, "region", "r", "", "region for generated profiles (default: the default_region setting, else the sso-session's sso_region)")
	syncCmd.Flags().BoolVar(&syncDryRun, "dry-run", false, "print what would change to stderr without writing anything")
	syncCmd.Flags().BoolVar(&syncPrune, "prune", false, "remove managed profiles that SSO no longer returns")
	syncCmd.Flags().BoolVar(&syncAdopt, "adopt", false, "move covered hand-written profiles into the managed block under the generated name")
	rootCmd.AddCommand(syncCmd)
}
