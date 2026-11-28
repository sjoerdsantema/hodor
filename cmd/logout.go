package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/creds"
	"github.com/sjoerdsantema/hodor/internal/paths"
	"github.com/sjoerdsantema/hodor/internal/ssotoken"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"github.com/spf13/cobra"
)

var (
	logoutSession  string
	logoutProfile  string
	logoutAll      bool
	logoutNoRevoke bool
)

var logoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Remove the cached SSO token and cached role credentials",
	Long: `Sign out of an AWS IAM Identity Center (SSO) session: revoke the session
at the SSO portal (skipped with --no-revoke or when offline), delete its token
from the SSO token cache (~/.aws/sso/cache) and delete the role credentials
hodor cached for every profile of that session.

Without flags hodor logs out of the sso-session named by the
default_sso_session setting, else the only sso-session in the AWS config file
(or the only legacy start URL when there are no sso-sessions). Other files in
the SSO cache dir, such as other AWS CLI sessions, are left alone.

Shells that already assumed a role keep their AWS_* variables until you run
` + "`hodor -u`" + ` in them.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if logoutSession != "" && logoutProfile != "" {
			return fmt.Errorf("use either --session or --profile, not both")
		}
		if logoutAll && (logoutSession != "" || logoutProfile != "") {
			return fmt.Errorf("--all cannot be combined with --session or --profile")
		}
		configPath := paths.AWSConfigFile()
		profiles, err := awsconfig.Load(configPath)
		if err != nil {
			return err
		}

		var targets []ssotoken.Target
		var profileNames []string
		if logoutAll {
			targets, err = allTargets(configPath, profiles)
			if err != nil {
				return err
			}
			for _, p := range profiles {
				profileNames = append(profileNames, p.Name)
			}
		} else {
			t, err := resolveTarget(configPath, logoutSession, logoutProfile)
			if err != nil {
				return err
			}
			targets = []ssotoken.Target{t}
			for _, p := range profiles {
				if sameTarget(ssotoken.TargetForProfile(p), t) {
					profileNames = append(profileNames, p.Name)
				}
			}
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()

		out := os.Stderr
		for _, t := range targets {
			res, err := ssotoken.Logout(ctx, t, !logoutNoRevoke)
			if res.RevokeErr != nil {
				fmt.Fprintf(out, "hodor: warning: could not revoke %s at the SSO portal: %v\n", t, res.RevokeErr)
			}
			if err != nil {
				return err
			}
			switch {
			case res.RemovedTokens > 0:
				fmt.Fprintf(out, "%s %s for %s\n", ui.Prefix(), ui.Success("removed SSO token"), ui.Info(targetLabel(t)))
			default:
				fmt.Fprintf(out, "%s %s for %s\n", ui.Prefix(), ui.Dim("no cached SSO token"), ui.Info(targetLabel(t)))
			}
		}

		var n int
		if logoutAll {
			n, err = creds.ClearAll(profileNames)
		} else {
			n, err = creds.ClearCache(profileNames)
		}
		if err != nil {
			return fmt.Errorf("clearing cached role credentials: %w", err)
		}
		fmt.Fprintf(out, "%s %s%s\n", ui.Prefix(),
			ui.Success(fmt.Sprintf("removed %d cached role credential%s", n, plural(n))), ui.Wink(ui.EventLogout))
		fmt.Fprintf(out, "%s %s\n", ui.Prefix(),
			ui.Dim("shells that already assumed a role keep their AWS_* variables until you run ")+ui.Code("`hodor -u`")+ui.Dim(" there"))
		return nil
	},
}

// allTargets returns every sso-session plus every distinct legacy start URL
// in the config.
func allTargets(configPath string, profiles []awsconfig.Profile) ([]ssotoken.Target, error) {
	sessions, err := awsconfig.LoadSessions(configPath)
	if err != nil {
		return nil, err
	}
	var targets []ssotoken.Target
	for _, s := range sessions {
		targets = append(targets, ssotoken.TargetForSession(s))
	}
	seen := map[string]bool{}
	for _, p := range profiles {
		if p.SSOSessionName != "" || seen[p.StartURL] {
			continue
		}
		seen[p.StartURL] = true
		targets = append(targets, ssotoken.TargetForProfile(p))
	}
	return targets, nil
}

// sameTarget reports whether a profile's target is the same SSO session as t.
func sameTarget(a, t ssotoken.Target) bool {
	if t.SessionName != "" {
		return a.SessionName == t.SessionName
	}
	return a.SessionName == "" && a.StartURL == t.StartURL
}

func targetLabel(t ssotoken.Target) string {
	if t.SessionName != "" {
		return "session " + t.SessionName
	}
	return t.StartURL
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func init() {
	logoutCmd.Flags().StringVar(&logoutSession, "session", "", "name of the [sso-session NAME] to log out of")
	logoutCmd.Flags().StringVar(&logoutProfile, "profile", "", "log out of the SSO session of this profile")
	logoutCmd.Flags().BoolVar(&logoutAll, "all", false, "log out of every SSO session in the config and remove all cached role credentials")
	logoutCmd.Flags().BoolVar(&logoutNoRevoke, "no-revoke", false, "skip revoking the session at the SSO portal (no network call)")
	rootCmd.AddCommand(logoutCmd)
}
