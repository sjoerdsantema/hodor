package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/paths"
	"github.com/sjoerdsantema/hodor/internal/settings"
	"github.com/sjoerdsantema/hodor/internal/ssotoken"
	ssosync "github.com/sjoerdsantema/hodor/internal/sync"
	"github.com/sjoerdsantema/hodor/internal/ui"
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
<config>.hodor-backup-<timestamp>.

Managed profiles that SSO no longer returns are kept unless pruned. In a
terminal, sync asks about each one: y removes it, n keeps it, all removes it
and all remaining ones. --prune removes them all without asking.

Needs a valid SSO token; in a terminal, hodor offers to log in when it has expired.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		configPath := paths.AWSConfigFile()
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()

		sess, err := syncTarget(configPath)
		if err != nil {
			s, region, ok, serr := offerSSOSetup(configPath)
			if serr != nil {
				return serr
			}
			if !ok {
				return err
			}
			if err := ensureSessionLogin(ctx, s); err != nil {
				return err
			}
			sess = s
			if syncRegion == "" {
				syncRegion = region
			}
		}
		return runSync(ctx, configPath, sess, syncRegion, syncDryRun, syncPrune, syncAdopt)
	},
}

// runSync writes a profile for every account and role the sso-session can
// access into the managed block of the AWS config file. regionFlag is the
// region for generated profiles ("" = settings, else the SSO region).
func runSync(ctx context.Context, configPath string, sess awsconfig.Session, regionFlag string, dryRun, prune, adopt bool) error {
	region := settings.SyncRegion(regionFlag, sess, loadSettings())

	tok, err := syncToken(ctx, sess)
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
	// The AWS CLI (and so kubectl and k9s) cannot parse a file that starts
	// with a byte order mark; hodor rewrites the file anyway, so drop it.
	hadBOM := bytes.HasPrefix(existing, awsconfig.BOM)
	existing = bytes.TrimPrefix(existing, awsconfig.BOM)
	desired := ssosync.DesiredProfiles(roles, sess, region)
	out, rep, err := ssosync.RenderManagedBlock(existing, desired, ssosync.RenderOptions{
		Session: sess.Name,
		Prune:   prune,
		Adopt:   adopt,
	})
	if err != nil {
		return err
	}
	if len(rep.Stale) > 0 && !prune && !dryRun && interactiveTerminal() {
		if names := askPrune(rep.Stale); len(names) > 0 {
			out, rep, err = ssosync.RenderManagedBlock(existing, desired, ssosync.RenderOptions{
				Session:    sess.Name,
				Adopt:      adopt,
				PruneNames: names,
			})
			if err != nil {
				return err
			}
		}
	}

	ssosync.PrintReport(os.Stderr, len(roles), rep)
	if hadBOM && !dryRun {
		fmt.Fprintln(os.Stderr, "Removing the byte order mark (BOM) at the start of the file; the AWS CLI cannot parse it.")
	}
	for _, pr := range awsconfig.CLIProblems(out) {
		ui.Warnf(os.Stderr, "the AWS CLI will not be able to parse %s: %s", configPath, pr)
	}
	switch {
	case dryRun:
		fmt.Fprintln(os.Stderr, "Dry run: nothing written.")
		return nil
	case !rep.Changed && !hadBOM:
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
}

// syncToken returns a valid SSO token for sess. When a login is needed and
// hodor runs in a terminal, it offers to run the device login right away
// instead of failing with a "run hodor login" hint.
func syncToken(ctx context.Context, sess awsconfig.Session) (ssotoken.Token, error) {
	target := ssotoken.TargetForSession(sess)
	tok, err := ssotoken.GetValidTokenFor(ctx, target)
	if err == nil || !errors.Is(err, ssotoken.ErrLoginRequired) || !interactiveTerminal() {
		return tok, err
	}
	ui.Warnf(os.Stderr, "%v", err)
	if !askYesNo(fmt.Sprintf("Log in to sso-session %s now? [Y/n] ", sess.Name)) {
		return ssotoken.Token{}, err
	}
	tok, err = ssotoken.Login(ctx, target, ssotoken.LoginOptions{Out: os.Stderr})
	if ctx.Err() != nil {
		return ssotoken.Token{}, fmt.Errorf("login cancelled")
	}
	return tok, err
}

// askPrune asks, per managed profile that SSO no longer returns, whether to
// remove it: y removes it, n (or empty) keeps it, all (or a) removes it and every
// profile after it. EOF keeps the rest.
func askPrune(stale []string) map[string]bool {
	fmt.Fprintf(os.Stderr, "%d managed profiles are no longer returned by SSO.\n", len(stale))
	names := map[string]bool{}
	for i, name := range stale {
		for {
			fmt.Fprintf(os.Stderr, "Remove %s? [y/N/all] ", ui.Profile(name))
			line, err := promptIn.ReadString('\n')
			if err != nil && line == "" {
				fmt.Fprintln(os.Stderr)
				return names
			}
			switch strings.ToLower(strings.TrimSpace(line)) {
			case "y", "yes":
				names[name] = true
			case "", "n", "no":
			case "a", "all":
				for _, n := range stale[i:] {
					names[n] = true
				}
				return names
			default:
				ui.Warnf(os.Stderr, "answer y (remove), n (keep) or all (remove this and all remaining)")
				continue
			}
			break
		}
	}
	return names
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
		return awsconfig.Session{}, fmt.Errorf("no [sso-session NAME] section in %s; hodor sync needs one to reference from generated profiles", configPath)
	case 1:
		return sessions[0], nil
	}
	return awsconfig.Session{}, fmt.Errorf("multiple sso-sessions in %s; choose one with --session%s", configPath, sessionList(sessions))
}

func init() {
	syncCmd.Flags().StringVar(&syncSession, "session", "", "name of the [sso-session NAME] to sync (default: the default_sso_session setting, else the only one)")
	syncCmd.Flags().StringVarP(&syncRegion, "region", "r", "", "region for generated profiles (default: the default_region setting, else the sso-session's sso_region)")
	syncCmd.Flags().BoolVar(&syncDryRun, "dry-run", false, "print what would change to stderr without writing anything")
	syncCmd.Flags().BoolVar(&syncPrune, "prune", false, "remove managed profiles that SSO no longer returns, without asking")
	syncCmd.Flags().BoolVar(&syncAdopt, "adopt", false, "move covered hand-written profiles into the managed block under the generated name")
	rootCmd.AddCommand(syncCmd)
}
