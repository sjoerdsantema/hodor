package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"

	"github.com/sjoerdsantema/lieuwe/internal/awsconfig"
	"github.com/sjoerdsantema/lieuwe/internal/console"
	"github.com/sjoerdsantema/lieuwe/internal/creds"
	"github.com/spf13/cobra"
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
default_region setting, else its SSO region. --url prints the sign-in URL to stdout instead of opening it; the
URL contains a sign-in token, so treat it as a secret.`,
	Example: `  lieuwe console acme-dev/AdminAccess-111111111111
  lieuwe console acme-dev --service s3 --region eu-west-1
  lieuwe console acme-dev --url | pbcopy`,
	Args:              cobra.MaximumNArgs(1),
	ValidArgsFunction: completeProfiles,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		p, err := selectProfile(ctx, cmd, args)
		if err != nil {
			return err
		}
		return openConsole(ctx, p, profileRegion(consoleRegion, p), consoleService, consoleURL)
	},
}

// openConsole signs in to the console as p and opens it with macOS `open`,
// or prints the URL to stdout when printURL is set. The URL and the
// credentials are never written to stderr.
func openConsole(ctx context.Context, p awsconfig.Profile, region, service string, printURL bool) error {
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
		if err := exec.Command("open", loginURL).Run(); err != nil {
			return fmt.Errorf("could not open the browser with `open`: %v", err)
		}
		fmt.Fprintf(os.Stderr, "[%s] opened the %s console as %s in %s (%s)\n",
			p.Name, service, p.RoleName, p.AccountID, region)
	}
	rememberProfile(p.Name)
	return nil
}

func init() {
	f := consoleCmd.Flags()
	f.StringVar(&consoleService, "service", "", "console service to open, e.g. s3, ec2, cloudwatch (default: the console home)")
	f.StringVarP(&consoleRegion, "region", "r", "", "console region (default: the profile's region, else the default_region setting, else its SSO region)")
	f.BoolVar(&consoleURL, "url", false, "print the sign-in URL to stdout instead of opening the browser (it contains a sign-in token)")
	rootCmd.AddCommand(consoleCmd)
}
