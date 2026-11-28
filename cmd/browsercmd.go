package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/sjoerdsantema/lieuwe/internal/awsconfig"
	"github.com/sjoerdsantema/lieuwe/internal/browser"
	"github.com/sjoerdsantema/lieuwe/internal/paths"
	"github.com/spf13/cobra"
)

var browserCmdProfile string

// browserCmdCmd prints the argv `lieuwe console` would run, with the URL
// replaced by a placeholder. Diagnostic only: no network, no credentials,
// no browser, nothing created on disk.
var browserCmdCmd = &cobra.Command{
	Use:    "__browser-cmd --profile P [--browser b] [--isolate]",
	Short:  "Print the browser command lieuwe console would run, as JSON",
	Hidden: true,
	Args:   cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if browserCmdProfile == "" {
			return fmt.Errorf("--profile is required")
		}
		b, isolate, err := browserChoice(cmd.Flags())
		if err != nil {
			return err
		}
		// Resolve aliases the way console does, so the isolation dir matches.
		configPath := paths.AWSConfigFile()
		profiles, err := awsconfig.Load(configPath)
		if err != nil {
			return err
		}
		p, err := resolveProfile(configPath, profiles, browserCmdProfile)
		if err != nil {
			return err
		}
		if w := browser.Warning(b, isolate); w != "" {
			fmt.Fprintf(os.Stderr, "lieuwe: warning: %s\n", w)
		}
		argv, err := browser.Command(b, isolate, p.Name, browser.URLPlaceholder, paths.LieuweHome())
		if err != nil {
			return err
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false) // print <url> literally
		return enc.Encode(argv)
	},
}

func init() {
	f := browserCmdCmd.Flags()
	f.StringVar(&browserCmdProfile, "profile", "", "profile name or alias")
	addBrowserFlags(f)
	rootCmd.AddCommand(browserCmdCmd)
}
