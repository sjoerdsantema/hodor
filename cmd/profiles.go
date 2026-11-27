package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/sjoerdsantema/lieuwe/internal/awsconfig"
	"github.com/sjoerdsantema/lieuwe/internal/paths"
	"github.com/spf13/cobra"
)

var profilesJSON bool

var profilesCmd = &cobra.Command{
	Use:   "profiles",
	Short: "List the SSO profiles in the AWS config file",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		profiles, err := awsconfig.Load(paths.AWSConfigFile())
		if err != nil {
			return err
		}
		if profilesJSON {
			if profiles == nil {
				profiles = []awsconfig.Profile{}
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(profiles)
		}
		if len(profiles) == 0 {
			fmt.Fprintf(os.Stderr, "no SSO profiles found in %s\n", paths.AWSConfigFile())
			return nil
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "NAME\tACCOUNT\tROLE\tREGION")
		for _, p := range profiles {
			region := p.Region
			if region == "" {
				region = "-"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", p.Name, p.AccountID, p.RoleName, region)
		}
		return tw.Flush()
	},
}

func init() {
	profilesCmd.Flags().BoolVar(&profilesJSON, "json", false, "print profiles as a JSON array")
	rootCmd.AddCommand(profilesCmd)
}
