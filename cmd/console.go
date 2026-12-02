package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/browser"
	"github.com/sjoerdsantema/hodor/internal/console"
	"github.com/sjoerdsantema/hodor/internal/creds"
	"github.com/sjoerdsantema/hodor/internal/paths"
	"github.com/sjoerdsantema/hodor/internal/state"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	consoleService string
	consoleRegion  string
	consoleURL     bool

	consoleListServices bool
)

var consoleCmd = &cobra.Command{
	Use:   "console [profile]",
	Short: "Open the AWS console signed in as a profile's role",
	Long: `Open the AWS web console in the browser, signed in as the role of an SSO
profile, using the AWS federation sign-in endpoint.

-s/--service opens a specific console: a shorthand such as s3, ddb, kms,
vpc, iam, logs, cfn or ssm ("hodor console --list-services" shows them
all), or any console path name (the part after console.aws.amazon.com/).

Without a profile (or with an inexact name) a searchable profile list is
shown. The region is --region, else the profile's region, else the
default_region setting, else its SSO region. --url prints the sign-in URL to
stdout instead of opening it; the URL contains a sign-in token, so treat it
as a secret.

The browser is --browser, else the browser setting, else the system default.
--isolate (or the browser_isolation setting) opens chrome, brave or edge with
a separate user-data dir per profile, so consoles of different accounts can
be signed in side by side. Without isolation, hodor first signs the browser
out of any other console session, because AWS refuses a sign-in while one is
active. With isolation, hodor reuses the profile's console session while it
is valid and opens the console page directly; --fresh signs in again.`,
	Example: `  hodor console acme-dev/AdminAccess-111111111111
  hodor console acme-dev -s ddb
  hodor console acme-dev --service s3 --region eu-west-1
  hodor console acme-dev --browser chrome --isolate
  hodor console acme-dev --isolate --fresh
  hodor console acme-dev --url | pbcopy`,
	Args:              cobra.MaximumNArgs(1),
	ValidArgsFunction: completeProfiles,
	RunE: func(cmd *cobra.Command, args []string) error {
		if consoleListServices {
			return printServices()
		}
		b, isolate, err := browserChoice(cmd.Flags())
		if err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		p, err := selectProfile(ctx, cmd, args)
		if err != nil {
			return err
		}
		return openConsole(ctx, p, profileRegion(consoleRegion, p), consoleService, consoleURL, b, isolate, freshFlag)
	},
}

// consoleLogoutDelay is the pause between opening the console logout URL and
// the login URL, so the browser finishes the logout first.
const consoleLogoutDelay = 2 * time.Second

// Browser flags, shared by `hodor console` and the root -c path.
var (
	browserFlag string
	isolateFlag bool
	freshFlag   bool
)

// addFreshFlag adds --fresh, shared by `hodor console` and the root -c path.
func addFreshFlag(f *pflag.FlagSet) {
	f.BoolVar(&freshFlag, "fresh", false, "sign out and in again instead of reusing the isolated profile's console session")
}

func addBrowserFlags(f *pflag.FlagSet) {
	f.StringVar(&browserFlag, "browser", "", "browser to open the console in: "+strings.Join(browser.Names(), ", ")+" (default: the browser setting, else the system default)")
	f.BoolVar(&isolateFlag, "isolate", false, "use a separate browser profile per hodor profile (chrome, brave, edge; default: the browser_isolation setting)")
}

// browserChoice applies the precedence flag > settings > default (system
// default browser, no isolation) and validates the browser name.
func browserChoice(f *pflag.FlagSet) (string, bool, error) {
	s := loadSettings()
	b, isolate := s.Browser, s.BrowserIsolation
	if f.Changed("browser") {
		b = browserFlag
	}
	if f.Changed("isolate") {
		isolate = isolateFlag
	}
	b = browser.Normalize(b)
	if _, err := browser.Command(b, isolate, "", "", ""); err != nil {
		return "", false, err
	}
	return b, isolate, nil
}

// openConsole opens the console as p in the chosen browser (validated by
// browserChoice), or prints the sign-in URL to stdout when printURL is set.
// The URL and the credentials are never written to stderr.
//
// In an isolated browser profile, a console session hodor signed in earlier
// is reused while it is valid: the console page opens directly, without a
// new sign-in. fresh signs out and in again instead. A shared browser
// profile always signs out of any other console session first.
func openConsole(ctx context.Context, p awsconfig.Profile, region, service string, printURL bool, browserName string, isolate, fresh bool) error {
	destination, err := console.BuildDestination(region, service)
	if err != nil {
		return err
	}
	label := service
	if svc, ok := console.ResolveService(service); ok {
		label = svc.Name
	}
	isolated := !printURL && isolate && browser.Supports(browserName)

	if isolated && !fresh {
		if expires, ok := state.ConsoleSession(p.Name, p.AccountID, p.RoleName, time.Now()); ok {
			argv, err := browser.Command(browserName, isolate, p.Name, destination, paths.HodorHome())
			if err != nil {
				return err
			}
			if err := browser.Open(argv, destination); err != nil {
				return err
			}
			printConsoleOpened(p, label, region, browserName, isolated,
				fmt.Sprintf(" in the existing session (until %s)", expires.Local().Format("15:04")))
			ui.Hint(os.Stderr, "Signed out or seeing the AWS sign-in page? Add --fresh to sign in again.")
			rememberProfile(p.Name)
			return nil
		}
	}

	c, err := creds.Get(ctx, p, creds.Options{Out: os.Stderr})
	if err != nil {
		return err
	}
	loginURL, err := console.LoginURL(ctx, console.Credentials{
		AccessKeyID:     c.AccessKeyID,
		SecretAccessKey: c.SecretAccessKey,
		SessionToken:    c.SessionToken,
	}, region, service)
	if err != nil {
		return err
	}
	if printURL {
		if _, err := fmt.Fprintln(os.Stdout, loginURL); err != nil {
			return err
		}
		rememberProfile(p.Name)
		return nil
	}

	if w := browser.Warning(browserName, isolate); w != "" {
		ui.Warnf(os.Stderr, "%s", w)
	}
	// Sign out of any existing console session first: AWS refuses the login
	// while one is active. An isolated browser profile only ever holds this
	// profile's own session, so it needs this only with --fresh. The logout
	// cannot redirect to the login URL, so open both, with a pause so the
	// logout lands first.
	if !isolated || fresh {
		logoutArgv, err := browser.Command(browserName, isolate, p.Name, console.LogoutURL, paths.HodorHome())
		if err != nil {
			return err
		}
		if err := browser.Open(logoutArgv, ""); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(consoleLogoutDelay):
		}
	}
	argv, err := browser.Command(browserName, isolate, p.Name, loginURL, paths.HodorHome())
	if err != nil {
		return err
	}
	if err := browser.Open(argv, loginURL); err != nil {
		return err
	}
	if isolated {
		if err := state.RecordConsoleSession(p.Name, p.AccountID, p.RoleName, c.Expiration, time.Now()); err != nil {
			ui.Warnf(os.Stderr, "could not save %s: %v", state.ConsoleSessionsPath(), err)
		}
	}
	printConsoleOpened(p, label, region, browserName, isolated, "")
	if !isolated {
		ui.Hint(os.Stderr, ui.ConsoleSignoutHint)
	}
	rememberProfile(p.Name)
	return nil
}

// printConsoleOpened prints the "[profile] opened the ... console" line.
func printConsoleOpened(p awsconfig.Profile, label, region, browserName string, isolated bool, extra string) {
	where := ""
	if browserName != browser.Default {
		where = " with " + browserName
		if isolated {
			where += " (isolated profile)"
		}
	}
	what := ui.Info(label) + " console"
	if strings.HasPrefix(label, "console") {
		what = ui.Info(label) // "console home", not "console home console"
	}
	fmt.Fprintf(os.Stderr, "[%s] opened the %s as %s in %s (%s)%s%s%s\n",
		ui.Profile(p.Name), what, ui.Bold(p.RoleName), ui.Bold(p.AccountID), ui.Info(region), where, extra,
		ui.Wink(ui.EventConsole))
}

func init() {
	f := consoleCmd.Flags()
	addServiceFlag(consoleCmd, &consoleService)
	f.StringVarP(&consoleRegion, "region", "r", "", "console region (default: the profile's region, else the default_region setting, else its SSO region)")
	f.BoolVar(&consoleURL, "url", false, "print the sign-in URL to stdout instead of opening the browser (it contains a sign-in token)")
	f.BoolVar(&consoleListServices, "list-services", false, "list the --service shorthands and exit")
	addBrowserFlags(f)
	addFreshFlag(f)
	rootCmd.AddCommand(consoleCmd)
}

// addServiceFlag adds -s/--service to cmd, with shell completion of the
// known shorthands. Shared by `hodor console` and the root -c path.
func addServiceFlag(cmd *cobra.Command, target *string) {
	cmd.Flags().StringVarP(target, "service", "s", "", "console to open: a shorthand such as s3, ddb, kms, vpc (see \"hodor console --list-services\"), or a console path name (default: the console home)")
	_ = cmd.RegisterFlagCompletionFunc("service", func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		var out []string
		for _, n := range console.ServiceNames() {
			if strings.HasPrefix(n, strings.ToLower(toComplete)) {
				s, _ := console.Lookup(n)
				out = append(out, n+"\t"+s.Name)
			}
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	})
}

// printServices lists the --service shorthands on stdout.
func printServices() error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	for _, n := range console.ServiceNames() {
		s, _ := console.Lookup(n)
		fmt.Fprintf(w, "%s\t%s\n", n, s.Name)
	}
	return w.Flush()
}
