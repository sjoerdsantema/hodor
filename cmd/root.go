// Package cmd contains the cobra commands of the lieuwe CLI.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"github.com/sjoerdsantema/lieuwe/internal/awsconfig"
	"github.com/sjoerdsantema/lieuwe/internal/buildinfo"
	"github.com/sjoerdsantema/lieuwe/internal/creds"
	"github.com/sjoerdsantema/lieuwe/internal/paths"
	"github.com/sjoerdsantema/lieuwe/internal/shellenv"
	"github.com/sjoerdsantema/lieuwe/internal/ssotoken"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// shellEnv is set to "1" by the `lieuwe init` wrapper function when it will
// eval stdout.
const shellEnv = "LIEUWE_SHELL"

var (
	assumeUnset       bool
	assumeRegion      string
	assumeProfileOnly bool
)

var rootCmd = &cobra.Command{
	Use:   "lieuwe [profile]",
	Short: "Assume AWS IAM Identity Center (SSO) roles",
	Long: `Assume AWS IAM Identity Center (SSO) roles in the current shell.

With the shell wrapper installed (add this line to ~/.zshrc, or
~/.bash_profile for bash):

  eval "$(command lieuwe init zsh)"

  lieuwe <profile>   export role credentials for <profile> into this shell
  lieuwe -u          remove them again`,
	Args:         cobra.MaximumNArgs(1),
	SilenceUsage: true,
	Version:      buildinfo.Version,
	RunE:         runAssume,
}

func init() {
	// Explicitly requested help (--help, `lieuwe help`) goes to stdout so it
	// can be piped to grep/less. Errors and usage-on-error go to stderr;
	// stdout is otherwise reserved for machine-consumable output.
	rootCmd.SetOut(os.Stdout)
	rootCmd.SetErr(os.Stderr)
	rootCmd.SetVersionTemplate(fmt.Sprintf("lieuwe %s (%s, %s)\n", buildinfo.Version, buildinfo.Commit, buildinfo.Date))

	f := rootCmd.Flags()
	f.BoolVarP(&assumeUnset, "unset", "u", false, "remove lieuwe's AWS variables from the current shell")
	f.StringVarP(&assumeRegion, "region", "r", "", "region to export (default: the profile's region, else its SSO region)")
	f.BoolVar(&assumeProfileOnly, "profile-only", false, "export only AWS_PROFILE and the region; SDKs then refresh credentials from the SSO token themselves")
}

// Execute runs the root command and exits non-zero on error.
func Execute() {
	if os.Getenv(shellEnv) == "1" {
		// The wrapper evals stdout: keep help and usage text off it.
		rootCmd.SetOut(os.Stderr)
	}
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

// errSilent makes the command exit 1 without cobra printing "Error: ...";
// the message has already been written to stderr.
var errSilent = errors.New("exit status 1")

func runAssume(cmd *cobra.Command, args []string) error {
	if os.Getenv(shellEnv) != "1" {
		fmt.Fprint(os.Stderr, `lieuwe: changing the environment of your shell needs the lieuwe shell function.
Add this line to ~/.zshrc (or ~/.bash_profile for bash, with "init bash") and open a new terminal:

  eval "$(command lieuwe init zsh)"
`)
		cmd.SilenceErrors = true
		return errSilent
	}

	if assumeUnset {
		if len(args) > 0 {
			return errors.New("--unset does not take a profile")
		}
		_, err := shellenv.UnsetScript().WriteTo(os.Stdout)
		if err == nil {
			fmt.Fprintln(os.Stderr, "lieuwe: cleared AWS credentials from this shell")
		}
		return err
	}

	if len(args) == 0 {
		fmt.Fprint(os.Stderr, cmd.UsageString())
		cmd.SilenceErrors = true
		return errSilent
	}

	p, err := awsconfig.Find(paths.AWSConfigFile(), args[0])
	if err != nil {
		return err
	}
	region := assumeRegion
	if region == "" {
		region = p.Region
	}
	if region == "" {
		region = p.SSORegion
	}
	regionLabel := region
	if regionLabel == "" {
		regionLabel = "no region"
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if assumeProfileOnly {
		if err := ensureSSOLogin(ctx, p); err != nil {
			return err
		}
		if _, err := shellenv.ProfileOnlyScript(p.Name, region).WriteTo(os.Stdout); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "[%s] using profile %s in %s (%s); SDKs refresh credentials from the SSO session\n",
			p.Name, p.RoleName, p.AccountID, regionLabel)
		return nil
	}

	c, err := creds.Get(ctx, p, creds.Options{Out: os.Stderr})
	if err != nil {
		return err
	}
	script := shellenv.AssumeScript(p.Name, region, shellenv.Credentials{
		AccessKeyID:     c.AccessKeyID,
		SecretAccessKey: c.SecretAccessKey,
		SessionToken:    c.SessionToken,
		Expiration:      c.Expiration,
	})
	if _, err := script.WriteTo(os.Stdout); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "[%s] assumed %s in %s (%s), expires %s\n",
		p.Name, p.RoleName, p.AccountID, regionLabel, c.Expiration.Local().Format("15:04"))
	return nil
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
	fmt.Fprintf(os.Stderr, "lieuwe: %v\n", err)
	_, err = ssotoken.Login(ctx, ssotoken.TargetForProfile(p), ssotoken.LoginOptions{Out: os.Stderr})
	return err
}
