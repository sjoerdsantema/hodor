package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/browser"
	"github.com/sjoerdsantema/hodor/internal/console"
	"github.com/sjoerdsantema/hodor/internal/creds"
	"github.com/sjoerdsantema/hodor/internal/paths"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	consoleService string
	consoleRegion  string
	consoleURL     bool
)

var consoleCmd = &cobra.Command{
	Use:   "console [profile]",
	Short: "Open the AWS console signed in as a profile's role",
	Long: `Open the AWS web console in the browser, signed in as the role of an SSO
profile, using the AWS federation sign-in endpoint.

Without a profile (or with an inexact name) a searchable profile list is
shown. The region is --region, else the profile's region, else the
default_region setting, else its SSO region. --url prints the sign-in URL to
stdout instead of opening it; the URL contains a sign-in token, so treat it
as a secret.

The browser is --browser, else the browser setting, else the system default.
--isolate (or the browser_isolation setting) opens chrome, brave or edge with
a separate user-data dir per profile, so consoles of different accounts can
be signed in side by side.`,
	Example: `  hodor console acme-dev/AdminAccess-111111111111
  hodor console acme-dev --service s3 --region eu-west-1
  hodor console acme-dev --browser chrome --isolate
  hodor console acme-dev --url | pbcopy`,
	Args:              cobra.MaximumNArgs(1),
	ValidArgsFunction: completeProfiles,
	RunE: func(cmd *cobra.Command, args []string) error {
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
		return openConsole(ctx, p, profileRegion(consoleRegion, p), consoleService, consoleURL, b, isolate)
	},
}

// Browser flags, shared by `hodor console` and the root -c path.
var (
	browserFlag string
	isolateFlag bool
)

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

// openConsole signs in to the console as p and opens it in the chosen
// browser (validated by browserChoice), or prints the URL to stdout when printURL is set. The URL and
// the credentials are never written to stderr.
func openConsole(ctx context.Context, p awsconfig.Profile, region, service string, printURL bool, browserName string, isolate bool) error {
	if _, err := console.BuildDestination(region, service); err != nil {
		return err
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
	if service == "" {
		service = console.DefaultService
	}
	if printURL {
		if _, err := fmt.Fprintln(os.Stdout, loginURL); err != nil {
			return err
		}
	} else {
		if w := browser.Warning(browserName, isolate); w != "" {
			fmt.Fprintf(os.Stderr, "hodor: warning: %s\n", w)
		}
		argv, err := browser.Command(browserName, isolate, p.Name, loginURL, paths.HodorHome())
		if err != nil {
			return err
		}
		if err := browser.Open(argv, loginURL); err != nil {
			return err
		}
		where := ""
		if browserName != browser.Default {
			where = " with " + browserName
			if isolate && browser.Supports(browserName) {
				where += " (isolated profile)"
			}
		}
		fmt.Fprintf(os.Stderr, "[%s] opened the %s console as %s in %s (%s)%s%s\n",
			ui.Profile(p.Name), ui.Info(service), ui.Bold(p.RoleName), ui.Bold(p.AccountID), ui.Info(region), where,
			ui.Wink(ui.EventConsole))
	}
	rememberProfile(p.Name)
	return nil
}

func init() {
	f := consoleCmd.Flags()
	f.StringVar(&consoleService, "service", "", "console service to open, e.g. s3, ec2, cloudwatch (default: the console home)")
	f.StringVarP(&consoleRegion, "region", "r", "", "console region (default: the profile's region, else the default_region setting, else its SSO region)")
	f.BoolVar(&consoleURL, "url", false, "print the sign-in URL to stdout instead of opening the browser (it contains a sign-in token)")
	addBrowserFlags(f)
	rootCmd.AddCommand(consoleCmd)
}
