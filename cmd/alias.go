package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"text/tabwriter"

	"github.com/sjoerdsantema/lieuwe/internal/awsconfig"
	"github.com/sjoerdsantema/lieuwe/internal/paths"
	"github.com/sjoerdsantema/lieuwe/internal/settings"
	"github.com/spf13/cobra"
)

var aliasListJSON bool

var aliasCmd = &cobra.Command{
	Use:   "alias",
	Short: "Manage short aliases for profile names",
	Long: `Manage short aliases for long profile names. Aliases are stored in the
[aliases] section of lieuwe's settings file (~/.lieuwe/config) and work
wherever a profile is accepted:

  lieuwe alias set dev acme-dev/AdminAccess-111111111111
  lieuwe dev
  lieuwe console dev
  lieuwe exec dev -- aws sts get-caller-identity
  lieuwe creds dev

AWS_PROFILE is always set to the real profile name. A real profile name
takes precedence over an alias.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var aliasSetCmd = &cobra.Command{
	Use:   "set <alias> <profile>",
	Short: "Create or change an alias for a profile",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		alias, target := args[0], args[1]
		if err := settings.ValidateAliasName(alias); err != nil {
			return err
		}
		for _, w := range passThroughWords() {
			if alias == w {
				return fmt.Errorf("alias %q collides with the lieuwe command %q", alias, w)
			}
		}
		configPath := paths.AWSConfigFile()
		profiles, err := awsconfig.Load(configPath)
		if err != nil {
			return err
		}
		if _, ok := awsconfig.Lookup(profiles, alias); ok {
			return fmt.Errorf("alias %q collides with an existing profile name", alias)
		}
		if _, ok := awsconfig.Lookup(profiles, target); !ok {
			return fmt.Errorf("%w %q in %s", awsconfig.ErrProfileNotFound, target, configPath)
		}
		f, err := settings.Open()
		if err != nil {
			return err
		}
		if err := f.SetAlias(alias, target); err != nil {
			return err
		}
		if err := f.Save(); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "lieuwe: alias %s -> %s\n", alias, target)
		return nil
	},
}

var aliasListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List aliases as an ALIAS/PROFILE table (or --json)",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		f, err := settings.Open()
		if err != nil {
			return err
		}
		aliases := f.Aliases()
		if aliasListJSON {
			b, err := json.MarshalIndent(aliases, "", "  ")
			if err != nil {
				return err
			}
			fmt.Fprintln(os.Stdout, string(b))
			return nil
		}
		names := make([]string, 0, len(aliases))
		for a := range aliases {
			names = append(names, a)
		}
		sort.Strings(names)
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ALIAS\tPROFILE")
		for _, a := range names {
			fmt.Fprintf(w, "%s\t%s\n", a, aliases[a])
		}
		return w.Flush()
	},
}

var aliasRmCmd = &cobra.Command{
	Use:     "rm <alias>",
	Aliases: []string{"remove", "unset"},
	Short:   "Remove an alias",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		f, err := settings.Open()
		if err != nil {
			return err
		}
		if !f.RemoveAlias(args[0]) {
			return fmt.Errorf("no alias %q", args[0])
		}
		return f.Save()
	},
}

func init() {
	aliasListCmd.Flags().BoolVar(&aliasListJSON, "json", false, "print the aliases as a JSON object (alias -> profile)")
	aliasCmd.AddCommand(aliasSetCmd, aliasListCmd, aliasRmCmd)
	rootCmd.AddCommand(aliasCmd)
}
