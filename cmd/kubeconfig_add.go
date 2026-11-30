package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/sjoerdsantema/hodor/internal/creds"
	"github.com/sjoerdsantema/hodor/internal/ekscluster"
	"github.com/sjoerdsantema/hodor/internal/kubeconfig"
	"github.com/sjoerdsantema/hodor/internal/picker"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"github.com/spf13/cobra"
)

var (
	kcAddRegion string
	kcAddAlias  string
	kcAddUse    bool
)

var kubeconfigAddCmd = &cobra.Command{
	Use:   "add [profile] [cluster]",
	Short: "Add an EKS cluster to kubectl, pinned to a profile",
	Long: `Add one EKS cluster to your kubeconfig. Its user entry runs
` + "`aws --profile <profile> eks get-token`" + `, so kubectl reaches it whatever
profile is active in the shell, and with none active.

Without a profile a searchable profile list is shown; without a cluster the
clusters in that account and region are listed (picked automatically when
there is only one). The region is --region, else the profile's region, else
the default_region setting, else its SSO region.

The cluster and user entries are named after the cluster ARN, like
` + "`aws eks update-kubeconfig`" + `, so an existing entry for the same cluster is
replaced. The context is named --alias, else the ARN. Needs
eks:ListClusters (without a cluster argument) and eks:DescribeCluster.`,
	Example: `  hodor kubeconfig add
  hodor kubeconfig add acme-dev/Admin-111111111111
  hodor kubeconfig add acme-dev/Admin-111111111111 main --alias acme-dev --use
  hodor kubeconfig add acme-prod/Admin-222222222222 main -r eu-west-1`,
	Args:              cobra.MaximumNArgs(2),
	ValidArgsFunction: completeProfiles,
	RunE:              runKubeconfigAdd,
}

func init() {
	f := kubeconfigAddCmd.Flags()
	f.StringVarP(&kcAddRegion, "region", "r", "", "region of the cluster (default: the profile's region, else the default_region setting, else its SSO region)")
	f.StringVar(&kcAddAlias, "alias", "", "context name (default: the cluster ARN)")
	f.BoolVar(&kcAddUse, "use", false, "make it the current context")
	kubeconfigCmd.AddCommand(kubeconfigAddCmd)
}

func runKubeconfigAdd(cmd *cobra.Command, args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	p, err := selectProfile(ctx, cmd, args[:min(1, len(args))])
	if err != nil {
		return err
	}
	region := profileRegion(kcAddRegion, p)
	if region == "" {
		return fmt.Errorf("no region for %s; pass --region", p.Name)
	}
	c, err := creds.Get(ctx, p, creds.Options{Out: os.Stderr})
	if err != nil {
		return err
	}
	client := ekscluster.New(region, c)

	var name string
	if len(args) == 2 {
		name = args[1]
	} else if name, err = chooseCluster(ctx, cmd, client, p.Name, region); err != nil {
		return err
	}

	info, err := client.Describe(ctx, name)
	if err != nil {
		if ekscluster.IsAccessDenied(err) {
			return fmt.Errorf("%w\n%s cannot describe EKS clusters; try another role", err, p.Name)
		}
		return err
	}

	path := kubeconfigTarget()
	data, err := readKubeconfig(path)
	if err != nil {
		return err
	}
	out, ctxName, err := kubeconfig.Upsert(data, kubeconfig.Cluster{
		ARN:      info.ARN,
		Name:     info.Name,
		Region:   region,
		Endpoint: info.Endpoint,
		CAData:   info.CAData,
		Profile:  p.Name,
		Context:  kcAddAlias,
	}, kcAddUse)
	if err != nil {
		return err
	}

	s := ui.Stderr()
	verb := "+"
	if kubeconfig.Has(data, info.ARN, "") {
		verb = "~"
	}
	fmt.Fprintln(os.Stderr, s.Bold(path))
	fmt.Fprintf(os.Stderr, "  %s\n", s.Success(fmt.Sprintf("%s %s", verb, ctxName)))
	fmt.Fprintf(os.Stderr, "    %s\n", s.Dim(fmt.Sprintf("cluster %s in %s, --profile %s", info.Name, region, p.Name)))
	if kubeconfigDryRun {
		fmt.Fprintln(os.Stderr, "  dry run: nothing written")
		return nil
	}
	if err := writeKubeconfig(path, out); err != nil {
		return err
	}
	if kcAddUse {
		fmt.Fprintf(os.Stderr, "  switched to context %s\n", s.Code(ctxName))
	} else {
		fmt.Fprintf(os.Stderr, "  use it: %s\n", s.Code("kubectl config use-context "+shellQuoteIfNeeded(ctxName)))
	}
	return nil
}

// chooseCluster lists the clusters and picks one: the only one, else via
// the picker, else an error naming them.
func chooseCluster(ctx context.Context, cmd *cobra.Command, client *ekscluster.Client, profile, region string) (string, error) {
	names, err := client.List(ctx)
	if err != nil {
		if ekscluster.IsAccessDenied(err) {
			return "", fmt.Errorf("%w\n%s cannot list EKS clusters; pass the cluster name or try another role", err, profile)
		}
		return "", err
	}
	switch {
	case len(names) == 0:
		return "", fmt.Errorf("no EKS clusters for %s in %s (other region? use --region)", profile, region)
	case len(names) == 1:
		fmt.Fprintf(os.Stderr, "Found one EKS cluster in %s: %s\n", region, names[0])
		return names[0], nil
	case !picker.Available():
		return "", fmt.Errorf("%d EKS clusters in %s, name one: %s", len(names), region, strings.Join(names, ", "))
	}
	items := make([]picker.Item, len(names))
	for i, n := range names {
		items[i] = picker.Item{Name: n, Label: n}
	}
	name, err := picker.Choose(ctx,
		fmt.Sprintf("EKS clusters for %s in %s", profile, region),
		"type to filter · ↑/↓ to move · enter to add · esc to cancel",
		items)
	if errors.Is(err, picker.ErrCancelled) {
		cmd.SilenceErrors = true
		return "", exitCode(130)
	}
	return name, err
}

// shellQuoteIfNeeded single-quotes s when it has characters a shell would
// interpret (context names may be ARNs with colons and slashes, which are
// fine, or aliases with spaces).
func shellQuoteIfNeeded(s string) string {
	if strings.ContainsAny(s, " \t'\"$`\\!*?[]{}()<>|&;#~") {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	return s
}
