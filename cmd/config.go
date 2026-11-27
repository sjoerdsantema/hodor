package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/sjoerdsantema/lieuwe/internal/settings"
	"github.com/spf13/cobra"
)

var configListJSON bool

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Show or change lieuwe's settings (~/.lieuwe/config)",
	Long: `Show or change lieuwe's user settings, stored in LieuweHome()/config
(~/.lieuwe/config unless LIEUWE_HOME is set).

Settings:
` + settingsHelp(),
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var configListCmd = &cobra.Command{
	Use:   "list",
	Short: "Print the settings that are set as key=value lines (or --json)",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		f, err := settings.Open()
		if err != nil {
			return err
		}
		values := f.Values()
		if configListJSON {
			b, err := json.MarshalIndent(values, "", "  ")
			if err != nil {
				return err
			}
			fmt.Fprintln(os.Stdout, string(b))
			return nil
		}
		for _, name := range settings.KeyNames() {
			if v, ok := values[name]; ok {
				fmt.Fprintf(os.Stdout, "%s=%s\n", name, v)
			}
		}
		return nil
	},
}

var configGetCmd = &cobra.Command{
	Use:   "get <key>",
	Short: "Print the value of a setting (exit 1 when unset)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := settings.CheckKey(args[0]); err != nil {
			return err
		}
		f, err := settings.Open()
		if err != nil {
			return err
		}
		v, ok := f.Get(args[0])
		if !ok {
			cmd.SilenceErrors = true
			return errSilent
		}
		fmt.Fprintln(os.Stdout, v)
		return nil
	},
}

var configSetCmd = &cobra.Command{
	Use:   "set <key> <value>",
	Short: "Validate and store a setting",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		f, err := settings.Open()
		if err != nil {
			return err
		}
		if err := f.Set(args[0], args[1]); err != nil {
			return err
		}
		return f.Save()
	},
}

var configUnsetCmd = &cobra.Command{
	Use:   "unset <key>",
	Short: "Remove a setting",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		f, err := settings.Open()
		if err != nil {
			return err
		}
		had, err := f.Unset(args[0])
		if err != nil || !had {
			return err
		}
		return f.Save()
	},
}

var configPathCmd = &cobra.Command{
	Use:   "path",
	Short: "Print the location of the settings file",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Fprintln(os.Stdout, settings.Path())
		return nil
	},
}

func settingsHelp() string {
	var b strings.Builder
	for _, k := range settings.Keys() {
		fmt.Fprintf(&b, "  %-20s %s\n", k.Name, k.Description)
	}
	return strings.TrimRight(b.String(), "\n")
}

func init() {
	configListCmd.Flags().BoolVar(&configListJSON, "json", false, "print the settings as a JSON object")
	configCmd.AddCommand(configListCmd, configGetCmd, configSetCmd, configUnsetCmd, configPathCmd)
	rootCmd.AddCommand(configCmd)
}
