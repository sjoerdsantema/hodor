package cmd

import (
	"os"
	"sort"
	"strings"

	"github.com/sjoerdsantema/lieuwe/internal/awsconfig"
	"github.com/sjoerdsantema/lieuwe/internal/paths"
	"github.com/sjoerdsantema/lieuwe/internal/settings"
	"github.com/spf13/cobra"
)

// completeProfiles is the cobra ValidArgsFunction for commands whose first
// positional argument is a profile (root, console, creds). It completes the
// first argument only.
func completeProfiles(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return profileCompletions(toComplete), cobra.ShellCompDirectiveNoFileComp
}

// completeExecProfile completes the profile of `lieuwe exec [profile] --
// cmd`: only before `--`. After it the shell's default completion (files)
// applies to the command being run.
func completeExecProfile(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if dashTyped(os.Args) {
		return nil, cobra.ShellCompDirectiveDefault
	}
	return completeProfiles(cmd, args, toComplete)
}

// dashTyped reports whether the words of a completion request (`lieuwe
// __complete <words...> <toComplete>`) contain a `--` before the word being
// completed. cmd.ArgsLenAtDash() cannot be used here: during completion cobra
// reports a dash even when none was typed.
func dashTyped(argv []string) bool {
	for i, a := range argv {
		if a == cobra.ShellCompRequestCmd || a == cobra.ShellCompNoDescRequestCmd {
			words := argv[i+1:]
			if len(words) == 0 {
				return false
			}
			for _, w := range words[:len(words)-1] {
				if w == "--" {
					return true
				}
			}
			return false
		}
	}
	return false
}

// profileCompletions returns the SSO profile names and aliases starting with
// prefix, as cobra "value\tdescription" entries. Profiles are described as
// "<account id> <role>", aliases as "alias for <profile>". Any error (missing
// or broken AWS config or settings file) yields no candidates and no output:
// completion must never print to the terminal.
func profileCompletions(prefix string) []string {
	profiles, err := awsconfig.Load(paths.AWSConfigFile())
	if err != nil {
		return nil
	}
	var out []string
	for _, p := range profiles {
		if strings.HasPrefix(p.Name, prefix) {
			out = append(out, p.Name+"\t"+strings.TrimSpace(p.AccountID+" "+p.RoleName))
		}
	}
	if f, err := settings.Open(); err == nil {
		aliases := f.Aliases()
		names := make([]string, 0, len(aliases))
		for a := range aliases {
			names = append(names, a)
		}
		sort.Strings(names)
		for _, a := range names {
			if strings.HasPrefix(a, prefix) {
				out = append(out, a+"\talias for "+aliases[a])
			}
		}
	}
	return out
}
