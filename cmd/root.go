// Package cmd contains the cobra commands of the hodor CLI.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/browser"
	"github.com/sjoerdsantema/hodor/internal/buildinfo"
	"github.com/sjoerdsantema/hodor/internal/creds"
	"github.com/sjoerdsantema/hodor/internal/paths"
	"github.com/sjoerdsantema/hodor/internal/picker"
	"github.com/sjoerdsantema/hodor/internal/settings"
	"github.com/sjoerdsantema/hodor/internal/shellenv"
	"github.com/sjoerdsantema/hodor/internal/ssotoken"
	"github.com/sjoerdsantema/hodor/internal/state"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// shellEnv is set to "1" by the `hodor init` wrapper function when it will
// eval stdout.
const shellEnv = "HODOR_SHELL"

var (
	assumeUnset       bool
	assumeRegion      string
	assumeProfileOnly bool
	assumeConsole     bool
	assumeService     string
)

var rootCmd = &cobra.Command{
	Use:   "hodor [profile]",
	Short: "Assume AWS IAM Identity Center (SSO) roles",
	Long: `Assume AWS IAM Identity Center (SSO) roles in the current shell.
hodor holds the door to your AWS accounts. (Hodor!)

With the shell wrapper installed (add this line to ~/.zshrc, or
~/.bash_profile for bash):

  eval "$(command hodor init zsh)"

  hodor             pick a profile from a searchable list, then assume it
  hodor <profile>   export role credentials for <profile> into this shell
                     (or an alias, see "hodor alias"; an inexact name
                     opens the list filtered on it)
  hodor <profile> -c
                     open the AWS console as <profile> in the browser
  hodor <profile> -s ddb
                     open a specific console (s3, ddb, kms, vpc, ...);
                     implies -c, see "hodor console --list-services"
  hodor -u          remove them again`,
	Args:              cobra.MaximumNArgs(1),
	ValidArgsFunction: completeProfiles,
	SilenceUsage:      true,
	SilenceErrors:     true, // Execute prints errors itself, as `✗ hodor: ...`
	Version:           buildinfo.Version,
	RunE:              runAssume,
}

func init() {
	// Explicitly requested help (--help, `hodor help`) goes to stdout so it
	// can be piped to grep/less. Errors and usage-on-error go to stderr;
	// stdout is otherwise reserved for machine-consumable output.
	rootCmd.SetOut(os.Stdout)
	rootCmd.SetErr(os.Stderr)
	rootCmd.SetVersionTemplate(fmt.Sprintf("hodor %s (%s, %s)\n", buildinfo.Version, buildinfo.Commit, buildinfo.Date))

	f := rootCmd.Flags()
	f.BoolVarP(&assumeUnset, "unset", "u", false, "remove hodor's AWS variables from the current shell")
	f.StringVarP(&assumeRegion, "region", "r", "", "region to export (default: the profile's region, else the default_region setting, else its SSO region)")
	f.BoolVar(&assumeProfileOnly, "profile-only", false, "export only AWS_PROFILE and the region; SDKs then refresh credentials from the SSO token themselves")
	f.BoolVarP(&assumeConsole, "console", "c", false, "open the AWS console for the profile in the browser instead of exporting credentials (signs the browser out of any other console session first unless isolated; see --isolate)")
	addServiceFlag(rootCmd, &assumeService)
	addBrowserFlags(f)
	addFreshFlag(f)
}

// Execute runs the root command and exits non-zero on error.
func Execute() {
	if os.Getenv(shellEnv) == "1" {
		// The wrapper evals stdout: keep help and usage text off it.
		rootCmd.SetOut(os.Stderr)
	}
	applyColorSetting()
	if err := rootCmd.Execute(); err != nil {
		var code exitCode
		if errors.As(err, &code) {
			os.Exit(int(code))
		}
		if !errors.Is(err, errSilent) {
			printError(err)
		}
		os.Exit(1)
	}
}

// printError reports err on stderr as `✗ hodor: <err>`, with a hint for an
// unknown profile. Cobra itself never prints errors (rootCmd.SilenceErrors),
// so flag and argument errors come through here too.
func printError(err error) {
	ui.Errorf(os.Stderr, "%v", err)
	if errors.Is(err, awsconfig.ErrProfileNotFound) {
		ui.Hint(os.Stderr, ui.UnknownProfileHint)
	}
}

// applyColorSetting applies the `color` setting to internal/ui, unless
// HODOR_COLOR or NO_COLOR already fixed the mode (precedence: HODOR_COLOR >
// NO_COLOR > setting > auto). It runs before every command, including
// __expiry-check and __complete, so it only reads one small file and stays
// silent: a missing, unreadable or broken settings file means auto here
// (commands that need settings warn about a broken file themselves).
func applyColorSetting() {
	if ui.ExplicitFromEnv() {
		return
	}
	s, err := settings.Load()
	// auto is the default: keep what the environment derived (e.g. never
	// under TERM=dumb).
	if err != nil || s.Color == "" || s.Color == "auto" {
		return
	}
	if m, err := ui.ParseMode(s.Color); err == nil {
		ui.SetMode(m)
	}
}

// errSilent makes the command exit 1 without Execute printing an error; the
// message has already been written to stderr.
var errSilent = errors.New("exit status 1")

// exitCode makes Execute exit with that status, printing nothing.
type exitCode int

func (c exitCode) Error() string { return fmt.Sprintf("exit status %d", int(c)) }

func runAssume(cmd *cobra.Command, args []string) error {
	if cmd.Flags().Changed("service") {
		// A service only makes sense in the console.
		assumeConsole = true
	}
	if assumeConsole && (assumeUnset || assumeProfileOnly) {
		return errors.New("--console/--service cannot be combined with --unset or --profile-only")
	}
	if !assumeConsole && (cmd.Flags().Changed("browser") || cmd.Flags().Changed("isolate") || cmd.Flags().Changed("fresh")) {
		return errors.New("--browser, --isolate and --fresh need --console or --service")
	}
	browserName, isolate := browser.Default, false
	if assumeConsole {
		var err error
		if browserName, isolate, err = browserChoice(cmd.Flags()); err != nil {
			return err
		}
	}
	// Opening the console does not change the shell, so it works without
	// the wrapper too.
	if !assumeConsole && os.Getenv(shellEnv) != "1" {
		missingWrapper()
		cmd.SilenceErrors = true
		return errSilent
	}

	if assumeUnset {
		if len(args) > 0 {
			return errors.New("--unset does not take a profile")
		}
		_, err := shellenv.UnsetScript().WriteTo(os.Stdout)
		if err == nil {
			fmt.Fprintf(os.Stderr, "%s %s%s\n", ui.Prefix(), ui.Success("cleared AWS credentials from this shell"), ui.Wink(ui.EventUnset))
		}
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	p, err := selectProfile(ctx, cmd, args)
	if err != nil {
		return err
	}

	region := profileRegion(assumeRegion, p)
	if assumeConsole {
		// Nothing goes to stdout, so the wrapper evals nothing.
		return openConsole(ctx, p, region, assumeService, false, browserName, isolate, freshFlag)
	}
	regionLabel := region
	if regionLabel == "" {
		regionLabel = "no region"
	}

	if assumeProfileOnly {
		if err := ensureSSOLogin(ctx, p); err != nil {
			return err
		}
		if _, err := shellenv.ProfileOnlyScript(p.Name, region).WriteTo(os.Stdout); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "[%s] using profile %s in %s (%s); SDKs refresh credentials from the SSO session%s\n",
			ui.Profile(p.Name), ui.Bold(p.RoleName), ui.Bold(p.AccountID), ui.Info(regionLabel), ui.Wink(ui.EventProfileOnly))
		isolationHint()
		rememberProfile(p.Name)
		return nil
	}

	c, err := creds.Get(ctx, p, creds.Options{Out: os.Stderr})
	if err != nil {
		return err
	}
	if _, err := shellenv.AssumeScript(p.Name, region, shellCreds(c)).WriteTo(os.Stdout); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "[%s] assumed %s in %s (%s), expires %s%s\n",
		ui.Profile(p.Name), ui.Bold(p.RoleName), ui.Bold(p.AccountID), ui.Info(regionLabel),
		ui.Success(c.Expiration.Local().Format("15:04")), ui.Wink(ui.EventAssume))
	isolationHint()
	rememberProfile(p.Name)
	return nil
}

// isolationHint points at the browser_isolation setting while it is off, so
// the console of one account does not sign out another. When it is on with a
// browser that cannot isolate, the console itself warns.
func isolationHint() {
	if !loadSettings().BrowserIsolation {
		ui.Hint(os.Stderr, ui.IsolationHint)
	}
}

// selectProfile resolves the profile argument, opening the picker when no
// profile is given (or it does not match exactly) and a terminal is
// available. Shared by the assume path and `hodor console`.
func selectProfile(ctx context.Context, cmd *cobra.Command, args []string) (awsconfig.Profile, error) {
	interactive := picker.Available()
	if len(args) == 0 && !interactive {
		fmt.Fprint(os.Stderr, cmd.UsageString())
		cmd.SilenceErrors = true
		return awsconfig.Profile{}, errSilent
	}

	configPath := paths.AWSConfigFile()
	if interactive && needsSSOSetup(configPath) {
		sess, region, ok, err := offerSSOSetup(configPath)
		if err != nil {
			return awsconfig.Profile{}, err
		}
		if ok {
			if err := loginAndSync(ctx, configPath, sess, region); err != nil {
				return awsconfig.Profile{}, err
			}
		}
	}
	profiles, err := awsconfig.Load(configPath)
	if err != nil {
		return awsconfig.Profile{}, err
	}
	query := ""
	if len(args) == 1 {
		query = args[0]
		p, err := resolveProfile(configPath, profiles, args[0])
		if err == nil {
			return p, nil
		}
		if !errors.Is(err, awsconfig.ErrProfileNotFound) || !interactive {
			return awsconfig.Profile{}, err
		}
	}

	st, _ := state.Load()
	name, err := picker.Pick(ctx, profiles, picker.Options{Preselect: st.LastProfile, Recent: st.RecentProfiles, Query: query})
	if errors.Is(err, picker.ErrCancelled) {
		cmd.SilenceErrors = true
		return awsconfig.Profile{}, exitCode(130)
	}
	if err != nil {
		return awsconfig.Profile{}, err
	}
	p, ok := awsconfig.Lookup(profiles, name)
	if !ok {
		return awsconfig.Profile{}, fmt.Errorf("%w %q", awsconfig.ErrProfileNotFound, name)
	}
	return p, nil
}

// resolveProfile is the single place where a profile argument is turned into
// a profile: exact profile name first, then a hodor alias. Unknown names
// wrap awsconfig.ErrProfileNotFound (callers may fall back to the picker); an
// alias to a missing profile is a *awsconfig.DanglingAliasError.
func resolveProfile(configPath string, profiles []awsconfig.Profile, name string) (awsconfig.Profile, error) {
	if p, ok := awsconfig.Lookup(profiles, name); ok {
		return p, nil
	}
	p, err := awsconfig.Resolve(profiles, name, loadAliases())
	if errors.Is(err, awsconfig.ErrProfileNotFound) {
		return p, fmt.Errorf("%w in %s", err, configPath)
	}
	return p, err
}

// loadAliases returns the profile aliases from the settings file. An
// unreadable settings file only warns.
func loadAliases() map[string]string {
	f, err := settings.Open()
	if err != nil {
		ui.Warnf(os.Stderr, "ignoring aliases: %v", err)
		return nil
	}
	return f.Aliases()
}

// profileRegion picks the region via settings.ResolveRegion: flag > profile
// region > default_region setting > SSO region. It never falls back to a
// hardcoded default.
func profileRegion(flag string, p awsconfig.Profile) string {
	return settings.ResolveRegion(flag, p, loadSettings())
}

// loadSettings returns the user settings. An unreadable settings file only
// warns, so a broken file never blocks assuming a role.
func loadSettings() settings.Settings {
	s, err := settings.Load()
	if err != nil {
		ui.Warnf(os.Stderr, "ignoring settings: %v", err)
	}
	return s
}

// rememberProfile records the profile as the most recently used one (picker
// order, `profiles --recent`). Failing to do so only warns on stderr: the
// credentials are already on stdout.
func rememberProfile(name string) {
	if err := state.RecordUse(name); err != nil {
		ui.Warnf(os.Stderr, "could not save %s: %v", state.Path(), err)
	}
}

// ensureSSOLogin makes sure a usable SSO token is cached for the profile,
// running the device login when needed and the session is interactive.
func ensureSSOLogin(ctx context.Context, p awsconfig.Profile) error {
	_, err := ssotoken.GetValidToken(ctx, p)
	if err == nil || !errors.Is(err, ssotoken.ErrLoginRequired) {
		return err
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stderr.Fd())) {
		return err
	}
	fmt.Fprintf(os.Stderr, "hodor: %v\n", err)
	_, err = ssotoken.Login(ctx, ssotoken.TargetForProfile(p), ssotoken.LoginOptions{Out: os.Stderr})
	return err
}
