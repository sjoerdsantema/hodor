package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/kubeconfig"
	"github.com/sjoerdsantema/hodor/internal/paths"
	"github.com/sjoerdsantema/hodor/internal/safewrite"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"github.com/spf13/cobra"
)

var (
	kubeconfigPath   string
	kubeconfigDryRun bool
)

var kubeconfigCmd = &cobra.Command{
	Use:   "kubeconfig",
	Short: "Add EKS clusters to kubectl, each pinned to its own AWS profile",
	Long: `Make kubectl use each EKS cluster's own AWS profile, whatever profile hodor
has active in the shell.

` + "`aws eks update-kubeconfig --profile X`" + ` stores the profile as an AWS_PROFILE
env var on the exec plugin. The AWS CLI ranks static credentials
(AWS_ACCESS_KEY_ID, ...) above AWS_PROFILE, so after ` + "`hodor <profile>`" + ` every
cluster gets a token for the assumed role and clusters in other accounts
answer Unauthorized. An explicit --profile argument ranks above
environment credentials.

This command rewrites every ` + "`aws eks get-token`" + ` user that has an AWS_PROFILE
env var: the profile moves to a leading ` + "`--profile <name>`" + ` argument and the
env var is removed. When that profile is not in the AWS config (for
example a Granted-style name such as acme-dev.Admin.111111111111 after
switching to ` + "`hodor sync`" + ` profiles), the one SSO profile with the same
account id and role name is pinned instead. Entries that already pass
--profile keep it, unless that profile is missing and can be remapped the
same way. Before writing, each file is backed up to <file>.hodor-backup-<timestamp>.

The profiles keep using the SSO login shared with the AWS CLI, so
kubectl works with no hodor profile active (after ` + "`hodor login`" + `).

To add clusters, use ` + "`hodor kubeconfig add`" + ` (one cluster, interactive) or
` + "`hodor kubeconfig sync`" + ` (every cluster your profiles can see). Both write
pinned entries, so no separate step is needed.`,
	Example: `  hodor kubeconfig --dry-run
  hodor kubeconfig
  hodor kubeconfig --kubeconfig ~/.kube/work.yaml`,
	Args: cobra.NoArgs,
	RunE: runKubeconfig,
}

func init() {
	f := kubeconfigCmd.PersistentFlags()
	f.StringVar(&kubeconfigPath, "kubeconfig", "", "kubeconfig file (default: the files in $KUBECONFIG, else ~/.kube/config; add and sync write to the first)")
	f.BoolVar(&kubeconfigDryRun, "dry-run", false, "print what would change to stderr without writing anything")
	rootCmd.AddCommand(kubeconfigCmd)
}

// kubeconfigTarget is the file add and sync write to: --kubeconfig, else
// the first file in $KUBECONFIG (even if missing), else ~/.kube/config.
func kubeconfigTarget() string {
	if kubeconfigPath != "" {
		return paths.ExpandHome(kubeconfigPath)
	}
	for _, p := range filepath.SplitList(os.Getenv("KUBECONFIG")) {
		if p != "" {
			return paths.ExpandHome(p)
		}
	}
	return paths.ExpandHome(filepath.Join("~", ".kube", "config"))
}

// readKubeconfig returns the file's contents; a missing file is empty.
func readKubeconfig(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("reading kubeconfig: %w", err)
	}
	return data, nil
}

// writeKubeconfig replaces path with data, keeping a backup, and reports it.
func writeKubeconfig(path string, data []byte) error {
	backup, err := safewrite.ReplaceWithBackup(path, data)
	if err != nil {
		return err
	}
	if backup != "" {
		fmt.Fprintf(os.Stderr, "  backup: %s\n", backup)
	}
	fmt.Fprintf(os.Stderr, "  %s\n", ui.Success("updated "+path))
	return nil
}

func runKubeconfig(cmd *cobra.Command, args []string) error {
	profiles, err := awsconfig.Load(paths.AWSConfigFile())
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, p := range profiles {
		known[p.Name] = true
	}
	resolve := kubeconfig.MatchProfile(profiles)

	s := ui.Stderr()
	for _, path := range kubeconfig.Paths(paths.ExpandHome(kubeconfigPath)) {
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading kubeconfig: %w", err)
		}
		out, rep, err := kubeconfig.Pin(data, resolve)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}

		fmt.Fprintln(os.Stderr, s.Bold(path))
		if len(rep.Entries) == 0 {
			fmt.Fprintf(os.Stderr, "  %s\n", s.Dim("no `aws eks get-token` users"))
		}
		for _, e := range rep.Entries {
			switch e.Status {
			case kubeconfig.Pinned:
				fmt.Fprintf(os.Stderr, "  %s\n", s.Success(fmt.Sprintf("~ %s -> --profile %s", e.User, e.Profile)))
			case kubeconfig.Remapped:
				fmt.Fprintf(os.Stderr, "  %s\n", s.Success(fmt.Sprintf("~ %s -> --profile %s", e.User, e.Profile)))
				fmt.Fprintf(os.Stderr, "    %s\n", s.Dim(fmt.Sprintf("was %s, which is not in %s", e.From, paths.AWSConfigFile())))
			case kubeconfig.AlreadyPinned:
				fmt.Fprintf(os.Stderr, "  %s\n", s.Dim(fmt.Sprintf("= %s already uses --profile %s", e.User, e.Profile)))
			case kubeconfig.NoProfile:
				fmt.Fprintf(os.Stderr, "  %s\n", s.Warn(fmt.Sprintf("! %s has no profile; it uses the shell's active credentials", e.User)))
			}
			if e.Profile != "" && !known[e.Profile] {
				fmt.Fprintf(os.Stderr, "    %s\n", s.Warn(fmt.Sprintf("profile %s is not an SSO profile in %s", e.Profile, paths.AWSConfigFile())))
			}
		}

		switch {
		case !rep.Changed:
			fmt.Fprintln(os.Stderr, "  up to date")
			continue
		case kubeconfigDryRun:
			fmt.Fprintln(os.Stderr, "  dry run: nothing written")
			continue
		}
		if err := writeKubeconfig(path, out); err != nil {
			return err
		}
	}
	return nil
}
