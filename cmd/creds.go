package cmd

import (
	"context"
	"encoding/json"
	"os"
	"os/signal"
	"time"

	"github.com/sjoerdsantema/lieuwe/internal/awsconfig"
	"github.com/sjoerdsantema/lieuwe/internal/creds"
	"github.com/sjoerdsantema/lieuwe/internal/paths"
	"github.com/spf13/cobra"
)

var credsRefresh bool

// credentialProcessOutput is the AWS credential_process JSON format.
type credentialProcessOutput struct {
	Version         int
	AccessKeyId     string
	SecretAccessKey string
	SessionToken    string
	Expiration      string
}

var credsCmd = &cobra.Command{
	Use:   "creds <profile|alias>",
	Short: "Print role credentials as credential_process JSON",
	Long: `Print temporary role credentials for an SSO profile in the AWS
credential_process format (Version 1) on stdout.

Credentials are cached in the macOS Keychain (service "lieuwe") and reused
while at least 5 minutes remain. Use it from ~/.aws/config as:

  credential_process = lieuwe creds <profile>`,
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: completeProfiles,
	RunE: func(cmd *cobra.Command, args []string) error {
		configPath := paths.AWSConfigFile()
		profiles, err := awsconfig.Load(configPath)
		if err != nil {
			return err
		}
		p, err := resolveProfile(configPath, profiles, args[0])
		if err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		c, err := creds.Get(ctx, p, creds.Options{ForceRefresh: credsRefresh})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(credentialProcessOutput{
			Version:         1,
			AccessKeyId:     c.AccessKeyID,
			SecretAccessKey: c.SecretAccessKey,
			SessionToken:    c.SessionToken,
			Expiration:      c.Expiration.UTC().Format(time.RFC3339),
		})
	},
}

func init() {
	credsCmd.Flags().BoolVar(&credsRefresh, "refresh", false, "ignore cached credentials and fetch new ones")
	rootCmd.AddCommand(credsCmd)
}
