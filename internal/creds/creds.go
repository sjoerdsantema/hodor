// Package creds exchanges a cached SSO access token for temporary role
// credentials and caches them (macOS Keychain or file) until shortly before
// they expire.
package creds

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sso"
	ssotypes "github.com/aws/aws-sdk-go-v2/service/sso/types"
	"github.com/sjoerdsantema/lieuwe/internal/awsconfig"
	"github.com/sjoerdsantema/lieuwe/internal/ssotoken"
	"golang.org/x/term"
)

// MinValidity is the minimum remaining lifetime for cached credentials to be
// returned without fetching new ones.
const MinValidity = 5 * time.Minute

// Credentials are temporary AWS role credentials. The JSON form (Go field
// names as keys) is the cache schema of both store backends.
type Credentials struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	Expiration      time.Time
}

// Valid reports whether c is complete and has at least MinValidity left.
func (c Credentials) Valid() bool {
	return c.AccessKeyID != "" && c.SecretAccessKey != "" && c.SessionToken != "" &&
		time.Until(c.Expiration) >= MinValidity
}

// Options controls Get.
type Options struct {
	// ForceRefresh skips the credential cache and always fetches new
	// credentials from the SSO portal.
	ForceRefresh bool
	// Store overrides the credential store; nil means NewStore().
	Store Store
	// Interactive enables automatically running the SSO login flow when the
	// SSO token is missing or expired. nil means: only when stdin and stderr
	// are terminals.
	Interactive *bool
	// Out receives human-readable login prompts; nil means os.Stderr.
	Out io.Writer
}

// Get returns role credentials for the profile. Cached credentials with at
// least MinValidity left are returned without any network call. Otherwise
// the SSO token is exchanged via sso:GetRoleCredentials and the result is
// cached. When the SSO login is required and the session is interactive,
// the device login flow runs once and the exchange is retried.
func Get(ctx context.Context, p awsconfig.Profile, opts Options) (Credentials, error) {
	store := opts.Store
	if store == nil {
		store = NewStore()
	}
	if !opts.ForceRefresh {
		c, ok, err := store.Load(p.Name)
		if err != nil {
			return Credentials{}, err
		}
		if ok && c.Valid() {
			return c, nil
		}
	}

	c, err := fetch(ctx, p)
	if errors.Is(err, ssotoken.ErrLoginRequired) && interactive(opts) {
		out := opts.Out
		if out == nil {
			out = os.Stderr
		}
		fmt.Fprintf(out, "lieuwe: %v\n", err)
		if _, lerr := ssotoken.Login(ctx, ssotoken.TargetForProfile(p), ssotoken.LoginOptions{Out: out}); lerr != nil {
			return Credentials{}, lerr
		}
		c, err = fetch(ctx, p)
	}
	if err != nil {
		return Credentials{}, err
	}
	if err := store.Save(p.Name, c); err != nil {
		return Credentials{}, err
	}
	return c, nil
}

// fetch exchanges the SSO access token for role credentials. A token the
// portal rejects is reported as ssotoken.ErrLoginRequired.
func fetch(ctx context.Context, p awsconfig.Profile) (Credentials, error) {
	tok, err := ssotoken.GetValidToken(ctx, p)
	if err != nil {
		return Credentials{}, err
	}
	client := sso.New(sso.Options{Region: p.SSORegion})
	out, err := client.GetRoleCredentials(ctx, &sso.GetRoleCredentialsInput{
		AccessToken: aws.String(tok.AccessToken),
		AccountId:   aws.String(p.AccountID),
		RoleName:    aws.String(p.RoleName),
	})
	if err != nil {
		var unauth *ssotypes.UnauthorizedException
		if errors.As(err, &unauth) {
			return Credentials{}, fmt.Errorf("%w: the SSO portal rejected the cached token; run `lieuwe login`", ssotoken.ErrLoginRequired)
		}
		return Credentials{}, fmt.Errorf("getting role credentials for %s (%s in %s): %w", p.Name, p.RoleName, p.AccountID, err)
	}
	rc := out.RoleCredentials
	if rc == nil {
		return Credentials{}, fmt.Errorf("getting role credentials for %s: empty response", p.Name)
	}
	return Credentials{
		AccessKeyID:     aws.ToString(rc.AccessKeyId),
		SecretAccessKey: aws.ToString(rc.SecretAccessKey),
		SessionToken:    aws.ToString(rc.SessionToken),
		Expiration:      time.UnixMilli(rc.Expiration).UTC(),
	}, nil
}

func interactive(opts Options) bool {
	if opts.Interactive != nil {
		return *opts.Interactive
	}
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
}
