package ssotoken

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssooidc"
	"github.com/aws/aws-sdk-go-v2/service/ssooidc/types"
)

const (
	clientName         = "lieuwe"
	deviceCodeGrant    = "urn:ietf:params:oauth:grant-type:device_code"
	defaultInterval    = 5 * time.Second
	slowDownIncrement  = 5 * time.Second
	registrationMargin = time.Hour
)

// LoginOptions configures Login.
type LoginOptions struct {
	// NoBrowser prints the verification URL instead of opening it.
	NoBrowser bool
	// Out receives human-readable progress (normally stderr).
	Out io.Writer
}

// Login runs the OIDC device authorization flow for the target: it
// registers (or reuses a cached) client, asks the user to approve the
// device code in the browser, polls for the token and writes it to the
// AWS CLI compatible token cache.
func Login(ctx context.Context, t Target, opts LoginOptions) (Token, error) {
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	client := newClient(t.Region)

	reg, err := clientRegistration(ctx, client, t)
	if err != nil {
		return Token{}, err
	}

	auth, err := client.StartDeviceAuthorization(ctx, &ssooidc.StartDeviceAuthorizationInput{
		ClientId:     aws.String(reg.ClientID),
		ClientSecret: aws.String(reg.ClientSecret),
		StartUrl:     aws.String(t.StartURL),
	})
	if err != nil {
		return Token{}, fmt.Errorf("starting device authorization for %s: %w", t, err)
	}

	url := aws.ToString(auth.VerificationUriComplete)
	if url == "" {
		url = aws.ToString(auth.VerificationUri)
	}
	fmt.Fprintf(out, "Logging in to %s\n", t)
	fmt.Fprintf(out, "Verification code: %s\n", aws.ToString(auth.UserCode))
	if opts.NoBrowser {
		fmt.Fprintf(out, "Open this URL in a browser and approve the request:\n  %s\n", url)
	} else if err := exec.Command("open", url).Run(); err != nil {
		fmt.Fprintf(out, "Could not open a browser (%v). Open this URL and approve the request:\n  %s\n", err, url)
	} else {
		fmt.Fprintf(out, "Opened your browser; if it did not open, visit:\n  %s\n", url)
	}
	fmt.Fprintln(out, "Waiting for approval...")

	interval := time.Duration(auth.Interval) * time.Second
	if interval <= 0 {
		interval = defaultInterval
	}
	deadline := time.Now().Add(time.Duration(auth.ExpiresIn) * time.Second)
	if auth.ExpiresIn <= 0 {
		deadline = time.Now().Add(10 * time.Minute)
	}

	for {
		if time.Now().After(deadline) {
			return Token{}, errors.New("device authorization expired before it was approved; run `lieuwe login` again")
		}
		select {
		case <-ctx.Done():
			return Token{}, ctx.Err()
		case <-time.After(interval):
		}

		res, err := client.CreateToken(ctx, &ssooidc.CreateTokenInput{
			ClientId:     aws.String(reg.ClientID),
			ClientSecret: aws.String(reg.ClientSecret),
			DeviceCode:   auth.DeviceCode,
			GrantType:    aws.String(deviceCodeGrant),
		})
		if err != nil {
			var pending *types.AuthorizationPendingException
			var slow *types.SlowDownException
			var expired *types.ExpiredTokenException
			var denied *types.AccessDeniedException
			switch {
			case errors.As(err, &pending):
				continue
			case errors.As(err, &slow):
				interval += slowDownIncrement
				continue
			case errors.As(err, &expired):
				return Token{}, errors.New("device authorization expired before it was approved; run `lieuwe login` again")
			case errors.As(err, &denied):
				return Token{}, errors.New("device authorization was denied")
			default:
				if ctx.Err() != nil {
					return Token{}, ctx.Err()
				}
				return Token{}, fmt.Errorf("creating SSO token: %w", err)
			}
		}

		tok := Token{
			StartURL:              t.StartURL,
			Region:                t.Region,
			AccessToken:           aws.ToString(res.AccessToken),
			ExpiresAt:             formatTime(time.Now().Add(time.Duration(res.ExpiresIn) * time.Second)),
			ClientID:              reg.ClientID,
			ClientSecret:          reg.ClientSecret,
			RegistrationExpiresAt: reg.ExpiresAt,
			RefreshToken:          aws.ToString(res.RefreshToken),
		}
		if err := writeToken(t, tok); err != nil {
			return Token{}, err
		}
		fmt.Fprintf(out, "Logged in; SSO session valid until %s\n", tok.Expiry().Local().Format("2006-01-02 15:04"))
		return tok, nil
	}
}

// clientRegistration returns a cached client registration that is valid for
// at least another hour, or registers a new client and caches it.
func clientRegistration(ctx context.Context, client *ssooidc.Client, t Target) (registration, error) {
	if reg, err := readRegistration(t); err == nil && reg.ClientID != "" && reg.ClientSecret != "" {
		if exp := parseTime(reg.ExpiresAt); time.Until(exp) > registrationMargin {
			return reg, nil
		}
	}
	in := &ssooidc.RegisterClientInput{
		ClientName: aws.String(clientName),
		ClientType: aws.String("public"),
	}
	if len(t.Scopes) > 0 {
		// Like the AWS CLI's device flow: registration scopes (sso-session
		// profiles) make CreateToken also return a refresh token.
		in.Scopes = t.Scopes
	}
	res, err := client.RegisterClient(ctx, in)
	if err != nil {
		return registration{}, fmt.Errorf("registering SSO OIDC client in %s: %w", t.Region, err)
	}
	reg := registration{
		ClientID:     aws.ToString(res.ClientId),
		ClientSecret: aws.ToString(res.ClientSecret),
		ExpiresAt:    formatTime(time.Unix(res.ClientSecretExpiresAt, 0)),
		Scopes:       t.Scopes,
	}
	if err := writeRegistration(t, reg); err != nil {
		return registration{}, err
	}
	return reg, nil
}
