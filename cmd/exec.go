package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/sjoerdsantema/lieuwe/internal/creds"
	"github.com/sjoerdsantema/lieuwe/internal/shellenv"
	"github.com/spf13/cobra"
)

var execRegion string

var execCmd = &cobra.Command{
	Use:   "exec [profile] -- <command> [args...]",
	Short: "Run one command with a profile's role credentials",
	Long: `Run one command with the role credentials of a profile, without changing
the current shell. Works without the shell wrapper.

The command gets AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, AWS_SESSION_TOKEN,
AWS_PROFILE, AWS_REGION, AWS_DEFAULT_REGION, AWS_CREDENTIAL_EXPIRATION and
LIEUWE_ACTIVE_PROFILE; AWS credential variables already in the environment are
replaced. lieuwe is replaced by the command, so its exit code, signals and
stdin/stdout/stderr pass through unchanged.

Without a profile (or with an inexact name) a searchable list opens when a
terminal is available.

  lieuwe exec my-profile -- aws sts get-caller-identity
  lieuwe exec my-profile -r us-east-1 -- ./deploy.sh`,
	Args:              cobra.ArbitraryArgs,
	ValidArgsFunction: completeExecProfile,
	SilenceUsage:      true,
	RunE:              runExec,
}

func init() {
	execCmd.Flags().StringVarP(&execRegion, "region", "r", "", "region for the command (default: the profile's region, else the default_region setting, else its SSO region)")
	rootCmd.AddCommand(execCmd)
}

func runExec(cmd *cobra.Command, args []string) error {
	dash := cmd.ArgsLenAtDash()
	if dash < 0 || dash > 1 || dash == len(args) {
		switch {
		case dash < 0:
			fmt.Fprintln(os.Stderr, "lieuwe: put -- before the command to run")
		case dash > 1:
			fmt.Fprintln(os.Stderr, "lieuwe: exec takes at most one profile before --")
		default:
			fmt.Fprintln(os.Stderr, "lieuwe: missing command after --")
		}
		fmt.Fprint(os.Stderr, cmd.UsageString())
		cmd.SilenceErrors = true
		return exitCode(2)
	}
	profileArgs, command := args[:dash], args[dash:]

	bin, err := exec.LookPath(command[0])
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	p, err := selectProfile(ctx, cmd, profileArgs)
	if err != nil {
		return err
	}
	c, err := creds.Get(ctx, p, creds.Options{Out: os.Stderr})
	if err != nil {
		return err
	}
	set, unset := shellenv.AssumeVars(p.Name, profileRegion(execRegion, p), shellCreds(c))
	// LIEUWE_SHELL would make a nested lieuwe believe its stdout is eval'd.
	env := shellenv.ChildEnv(os.Environ(), set, append(unset, shellEnv)...)
	rememberProfile(p.Name)

	stop()
	// Only returns on failure; on success the process is the command.
	if err := syscall.Exec(bin, command, env); err != nil {
		return fmt.Errorf("exec %s: %w", command[0], err)
	}
	return nil
}

// shellCreds converts role credentials to the shellenv form.
func shellCreds(c creds.Credentials) shellenv.Credentials {
	return shellenv.Credentials{
		AccessKeyID:     c.AccessKeyID,
		SecretAccessKey: c.SecretAccessKey,
		SessionToken:    c.SessionToken,
		Expiration:      c.Expiration,
	}
}
