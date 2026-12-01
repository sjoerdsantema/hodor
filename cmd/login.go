package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/paths"
	"github.com/sjoerdsantema/hodor/internal/settings"
	"github.com/sjoerdsantema/hodor/internal/ssotoken"
	"github.com/spf13/cobra"
)

var (
	loginSession   string
	loginProfile   string
	loginNoBrowser bool
)

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Sign in to the AWS SSO portal and cache the token (shared with the AWS CLI)",
	Long: `Sign in to an AWS IAM Identity Center (SSO) portal using the device
authorization flow and cache the SSO token in the AWS CLI v2 token cache
(~/.aws/sso/cache), so hodor and the AWS CLI share the same session.

Without flags hodor logs in to the sso-session named by the
default_sso_session setting (see ` + "`hodor config`" + `), else the only
sso-session in the AWS config file (or the only legacy start URL when there
are no sso-sessions).`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if loginSession != "" && loginProfile != "" {
			return fmt.Errorf("use either --session or --profile, not both")
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		configPath := paths.AWSConfigFile()
		target, err := loginTarget(configPath)
		if err != nil {
			if loginSession != "" || loginProfile != "" {
				return err
			}
			sess, region, ok, serr := offerSSOSetup(configPath)
			if serr != nil {
				return serr
			}
			if !ok {
				return err
			}
			// Setup ends by signing in and generating profiles.
			return loginAndSync(ctx, configPath, sess, region)
		}
		_, err = ssotoken.Login(ctx, target, ssotoken.LoginOptions{
			NoBrowser: loginNoBrowser,
			Out:       os.Stderr,
		})
		if ctx.Err() != nil {
			return fmt.Errorf("login cancelled")
		}
		return err
	},
}

// loginTarget resolves the SSO portal to log in to from the flags and the
// AWS config file.
func loginTarget(configPath string) (ssotoken.Target, error) {
	return resolveTarget(configPath, loginSession, loginProfile)
}

// resolveTarget picks an SSO portal: the profile's (--profile) > the named
// sso-session (--session) > the default_sso_session setting > the only
// sso-session in the config > the only legacy start URL. Shared by login and
// logout.
func resolveTarget(configPath, session, profile string) (ssotoken.Target, error) {
	if profile != "" {
		profiles, err := awsconfig.Load(configPath)
		if err != nil {
			return ssotoken.Target{}, err
		}
		p, err := resolveProfile(configPath, profiles, profile)
		if err != nil {
			return ssotoken.Target{}, err
		}
		return ssotoken.TargetForProfile(p), nil
	}

	sessions, err := awsconfig.LoadSessions(configPath)
	if err != nil {
		return ssotoken.Target{}, err
	}
	if session != "" || defaultSession() != "" {
		s, err := pickSession(configPath, sessions, session)
		if err != nil {
			return ssotoken.Target{}, err
		}
		return ssotoken.TargetForSession(s), nil
	}
	if len(sessions) == 1 {
		return ssotoken.TargetForSession(sessions[0]), nil
	}
	if len(sessions) > 1 {
		return ssotoken.Target{}, fmt.Errorf("multiple sso-sessions in %s; choose one with --session%s", configPath, sessionList(sessions))
	}

	// No sso-sessions: fall back to a single legacy start URL.
	profiles, err := awsconfig.Load(configPath)
	if err != nil {
		return ssotoken.Target{}, err
	}
	targets := map[string]ssotoken.Target{}
	for _, p := range profiles {
		if p.SSOSessionName == "" {
			targets[p.StartURL] = ssotoken.TargetForProfile(p)
		}
	}
	switch len(targets) {
	case 0:
		return ssotoken.Target{}, fmt.Errorf("no SSO sessions or SSO profiles found in %s (run `hodor setup`)", configPath)
	case 1:
		for _, t := range targets {
			return t, nil
		}
	}
	return ssotoken.Target{}, fmt.Errorf("multiple SSO start URLs in %s; choose one with --profile", configPath)
}

// defaultSession returns the default_sso_session setting, or "".
func defaultSession() string {
	return loadSettings().DefaultSSOSession
}

// pickSession returns the sso-session named by flag, else the one named by
// the default_sso_session setting. Errors say where the name came from.
// Callers handle the case where neither is set.
func pickSession(configPath string, sessions []awsconfig.Session, flag string) (awsconfig.Session, error) {
	name, source := flag, ""
	if name == "" {
		name, source = defaultSession(), " (from the "+settings.KeyDefaultSSOSession+" setting in "+settings.Path()+")"
	}
	for _, s := range sessions {
		if s.Name == name {
			return s, nil
		}
	}
	return awsconfig.Session{}, fmt.Errorf("unknown sso-session %q%s in %s%s", name, source, configPath, sessionList(sessions))
}

func sessionList(sessions []awsconfig.Session) string {
	if len(sessions) == 0 {
		return ""
	}
	names := make([]string, len(sessions))
	for i, s := range sessions {
		names[i] = s.Name
	}
	return " (available: " + strings.Join(names, ", ") + ")"
}

func init() {
	loginCmd.Flags().StringVar(&loginSession, "session", "", "name of the [sso-session NAME] to log in to")
	loginCmd.Flags().StringVar(&loginProfile, "profile", "", "log in to the SSO portal of this profile")
	loginCmd.Flags().BoolVar(&loginNoBrowser, "no-browser", false, "print the verification URL to stderr instead of opening a browser")
	rootCmd.AddCommand(loginCmd)
}
