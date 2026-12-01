package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/creds"
	"github.com/sjoerdsantema/hodor/internal/ekscluster"
	"github.com/sjoerdsantema/hodor/internal/kubeconfig"
	"github.com/sjoerdsantema/hodor/internal/paths"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"github.com/spf13/cobra"
)

// kcSyncWorkers bounds the accounts scanned at once.
const kcSyncWorkers = 8

var (
	kcSyncRegions []string
	kcSyncRoles   []string
	kcSyncFilter  string
)

var kubeconfigSyncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Add every EKS cluster your profiles can see to kubectl",
	Long: `Scan your accounts for EKS clusters and add the ones missing from your
kubeconfig, each pinned to the profile that found it (see ` + "`hodor kubeconfig add`" + `).

One profile per account is used. With --role, it is the account's profile
with the first listed role that exists; without --role, accounts with
several profiles are skipped and reported, so hodor never guesses which
role kubectl should use; in a terminal hodor asks which role to use for
each such account instead. Each account is scanned in --region (repeatable or
comma-separated), else in the profile's region.

Clusters already in the kubeconfig (same ARN or API endpoint) are left
alone; use ` + "`hodor kubeconfig add`" + ` to replace one. Accounts where the role may
not list clusters are counted, not reported as errors. New contexts are
named after the cluster ARN.

This makes one or more API calls per account, so narrow it with --filter
or --role when you have access to many accounts.`,
	Example: `  hodor kubeconfig sync --role SRFullAdmin --dry-run
  hodor kubeconfig sync --role SRFullAdmin -r eu-central-1,eu-west-1
  hodor kubeconfig sync --filter prod --role ReadOnly --role Admin`,
	Args: cobra.NoArgs,
	RunE: runKubeconfigSync,
}

func init() {
	f := kubeconfigSyncCmd.Flags()
	f.StringSliceVarP(&kcSyncRegions, "region", "r", nil, "regions to scan (default: each profile's region)")
	f.StringSliceVar(&kcSyncRoles, "role", nil, "role names to use, in order of preference (repeatable or comma-separated)")
	f.StringVar(&kcSyncFilter, "filter", "", "only profiles whose name contains this text (case-insensitive)")
	kubeconfigCmd.AddCommand(kubeconfigSyncCmd)
}

// syncFound is one cluster a scan found.
type syncFound struct {
	profile string
	region  string
	info    ekscluster.Info
}

// syncScan is the outcome of scanning one account.
type syncScan struct {
	profile  awsconfig.Profile
	found    []syncFound
	denied   bool
	problems []string
}

func runKubeconfigSync(cmd *cobra.Command, args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	profiles, err := awsconfig.Load(paths.AWSConfigFile())
	if err != nil {
		return err
	}
	chosen, ambiguous := pickSyncProfiles(profiles, kcSyncFilter, kcSyncRoles)
	if len(ambiguous) > 0 && interactiveTerminal() {
		var picked []awsconfig.Profile
		picked, ambiguous = askSyncRoles(ambiguous)
		chosen = append(chosen, picked...)
	}
	s := ui.Stderr()
	if len(chosen) == 0 {
		if len(ambiguous) > 0 {
			return fmt.Errorf("all %d matching accounts have several roles; choose with --role (e.g. --role %s)", len(ambiguous), ambiguous[0].roles[0])
		}
		return fmt.Errorf("no profiles match; check --filter and --role")
	}

	// Log in once per SSO session up front, so the parallel scans never
	// start several device logins.
	seen := map[string]bool{}
	for _, p := range chosen {
		key := p.SSOSessionName + "|" + p.StartURL
		if seen[key] {
			continue
		}
		seen[key] = true
		if err := ensureSSOLogin(ctx, p); err != nil {
			return err
		}
	}

	fmt.Fprintf(os.Stderr, "Scanning %d accounts for EKS clusters...\n", len(chosen))
	scans := make([]syncScan, len(chosen))
	sem := make(chan struct{}, kcSyncWorkers)
	var wg sync.WaitGroup
	for i, p := range chosen {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			scans[i] = scanAccount(ctx, p)
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return fmt.Errorf("sync cancelled")
	}

	path := kubeconfigTarget()
	data, err := readKubeconfig(path)
	if err != nil {
		return err
	}
	var added, existing, denied int
	var lines []string
	for _, sc := range scans {
		if sc.denied {
			denied++
		}
		for _, pr := range sc.problems {
			lines = append(lines, s.Warn(fmt.Sprintf("! %s: %s", sc.profile.Name, pr)))
		}
		for _, f := range sc.found {
			if kubeconfig.Has(data, f.info.ARN, f.info.Endpoint) {
				existing++
				lines = append(lines, s.Dim(fmt.Sprintf("= %s already in kubeconfig", f.info.ARN)))
				continue
			}
			data, _, err = kubeconfig.Upsert(data, kubeconfig.Cluster{
				ARN:      f.info.ARN,
				Name:     f.info.Name,
				Region:   f.region,
				Endpoint: f.info.Endpoint,
				CAData:   f.info.CAData,
				Profile:  f.profile,
			}, false)
			if err != nil {
				return err
			}
			added++
			lines = append(lines, s.Success(fmt.Sprintf("+ %s", f.info.ARN))+s.Dim(" via "+f.profile))
		}
	}

	fmt.Fprintln(os.Stderr, s.Bold(fmt.Sprintf("%s: %d added, %d already present, %d accounts without EKS access, %d skipped (several roles)",
		path, added, existing, denied, len(ambiguous))))
	for _, l := range lines {
		fmt.Fprintf(os.Stderr, "  %s\n", l)
	}
	for _, a := range ambiguous {
		fmt.Fprintf(os.Stderr, "  %s\n", s.Dim(fmt.Sprintf("? %s has roles %s; choose with --role", a.account, strings.Join(a.roles, ", "))))
	}

	switch {
	case added == 0:
		fmt.Fprintln(os.Stderr, "  nothing to add")
		return nil
	case kubeconfigDryRun:
		fmt.Fprintln(os.Stderr, "  dry run: nothing written")
		return nil
	}
	return writeKubeconfig(path, data)
}

// scanAccount lists and describes the clusters one profile can see.
func scanAccount(ctx context.Context, p awsconfig.Profile) syncScan {
	sc := syncScan{profile: p}
	no := false
	c, err := creds.Get(ctx, p, creds.Options{Interactive: &no})
	if err != nil {
		sc.problems = append(sc.problems, err.Error())
		return sc
	}
	regions := kcSyncRegions
	if len(regions) == 0 {
		if r := profileRegion("", p); r != "" {
			regions = []string{r}
		}
	}
	for _, region := range regions {
		client := ekscluster.New(region, c)
		names, err := client.List(ctx)
		if err != nil {
			if ekscluster.IsAccessDenied(err) {
				sc.denied = true
			} else {
				sc.problems = append(sc.problems, err.Error())
			}
			continue
		}
		for _, n := range names {
			info, err := client.Describe(ctx, n)
			if err != nil {
				sc.problems = append(sc.problems, err.Error())
				continue
			}
			sc.found = append(sc.found, syncFound{profile: p.Name, region: region, info: info})
		}
	}
	return sc
}

// syncAmbiguous is an account with several matching profiles and no --role
// to choose between them.
type syncAmbiguous struct {
	account  string
	roles    []string
	profiles []awsconfig.Profile // same order as roles
}

// pickSyncProfiles chooses one profile per account among those whose name
// contains filter: the first role in roles that the account has, or (without
// roles) the account's only profile. Accounts with several profiles and no
// roles are returned as ambiguous.
func pickSyncProfiles(profiles []awsconfig.Profile, filter string, roles []string) ([]awsconfig.Profile, []syncAmbiguous) {
	filter = strings.ToLower(filter)
	byAccount := map[string][]awsconfig.Profile{}
	var order []string
	for _, p := range profiles {
		if filter != "" && !strings.Contains(strings.ToLower(p.Name), filter) {
			continue
		}
		if _, ok := byAccount[p.AccountID]; !ok {
			order = append(order, p.AccountID)
		}
		byAccount[p.AccountID] = append(byAccount[p.AccountID], p)
	}

	var chosen []awsconfig.Profile
	var ambiguous []syncAmbiguous
	for _, acct := range order {
		ps := byAccount[acct]
		if len(roles) > 0 {
			if p, ok := firstWithRole(ps, roles); ok {
				chosen = append(chosen, p)
			}
			continue
		}
		if len(ps) == 1 {
			chosen = append(chosen, ps[0])
			continue
		}
		ps = append([]awsconfig.Profile(nil), ps...)
		sort.Slice(ps, func(i, j int) bool { return ps[i].RoleName < ps[j].RoleName })
		var rs []string
		for _, p := range ps {
			rs = append(rs, p.RoleName)
		}
		ambiguous = append(ambiguous, syncAmbiguous{account: accountLabel(ps[0]), roles: rs, profiles: ps})
	}
	return chosen, ambiguous
}

func firstWithRole(ps []awsconfig.Profile, roles []string) (awsconfig.Profile, bool) {
	for _, r := range roles {
		for _, p := range ps {
			if strings.EqualFold(p.RoleName, r) {
				return p, true
			}
		}
	}
	return awsconfig.Profile{}, false
}

// accountLabel names an account for messages: its name and id when known.
func accountLabel(p awsconfig.Profile) string {
	if p.AccountName != "" {
		return p.AccountName + " (" + p.AccountID + ")"
	}
	if i := strings.Index(p.Name, "/"); i > 0 {
		return p.Name[:i] + " (" + p.AccountID + ")"
	}
	return p.AccountID
}

// askSyncRoles asks, per account with several roles, which role kubectl
// should use (or to skip the account). After a choice it offers to use the
// same role for the remaining accounts that have it. It returns the chosen
// profiles and the accounts that were skipped.
func askSyncRoles(ambiguous []syncAmbiguous) ([]awsconfig.Profile, []syncAmbiguous) {
	s := ui.Stderr()
	fmt.Fprintf(os.Stderr, "%s %d accounts have several roles. Choose the role kubectl should use for each (or skip it).\n",
		ui.Prefix(), len(ambiguous))
	var chosen []awsconfig.Profile
	var skipped []syncAmbiguous
	done := make([]bool, len(ambiguous))
	for i, a := range ambiguous {
		if done[i] {
			continue
		}
		fmt.Fprintf(os.Stderr, "\n%s\n", s.Bold(a.account))
		for n, r := range a.roles {
			fmt.Fprintf(os.Stderr, "  %d) %s\n", n+1, r)
		}
		fmt.Fprintln(os.Stderr, "  s) skip this account")
		idx, ok := askRoleIndex(len(a.roles))
		if !ok {
			skipped = append(skipped, a)
			continue
		}
		chosen = append(chosen, a.profiles[idx])
		role := a.roles[idx]

		// Offer the same role for the other accounts that have it.
		var same []int
		for j := i + 1; j < len(ambiguous); j++ {
			if !done[j] && roleIndex(ambiguous[j].roles, role) >= 0 {
				same = append(same, j)
			}
		}
		if len(same) > 0 && askYesNo(fmt.Sprintf("Use %s for %s that %s it too? [Y/n] ", s.Bold(role), otherAccounts(len(same)), map[bool]string{true: "has", false: "have"}[len(same) == 1])) {
			for _, j := range same {
				done[j] = true
				chosen = append(chosen, ambiguous[j].profiles[roleIndex(ambiguous[j].roles, role)])
			}
		}
	}
	fmt.Fprintln(os.Stderr)
	return chosen, skipped
}

// askRoleIndex reads a role number (1..n, default 1) or "s" to skip. EOF
// skips.
func askRoleIndex(n int) (int, bool) {
	for {
		fmt.Fprintf(os.Stderr, "Role %s: ", ui.Dim("[1]"))
		line, err := promptIn.ReadString('\n')
		answer := strings.ToLower(strings.TrimSpace(line))
		if err != nil && answer == "" {
			fmt.Fprintln(os.Stderr)
			return 0, false
		}
		switch answer {
		case "":
			return 0, true
		case "s", "skip":
			return 0, false
		}
		var i int
		if _, err := fmt.Sscanf(answer, "%d", &i); err == nil && i >= 1 && i <= n && fmt.Sprint(i) == answer {
			return i - 1, true
		}
		ui.Warnf(os.Stderr, "enter a number from 1 to %d, or s to skip", n)
	}
}

func roleIndex(roles []string, role string) int {
	for i, r := range roles {
		if r == role {
			return i
		}
	}
	return -1
}

func otherAccounts(n int) string {
	if n == 1 {
		return "the other account"
	}
	return fmt.Sprintf("the %d other accounts", n)
}
