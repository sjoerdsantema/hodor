package ssotoken

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssooidc"
	"github.com/sjoerdsantema/lieuwe/internal/awsconfig"
)

// MinValidity is the minimum remaining lifetime for a cached token to be
// returned as valid.
const MinValidity = 5 * time.Minute

// ErrLoginRequired means there is no usable cached SSO token and the user
// has to run `lieuwe login`.
var ErrLoginRequired = errors.New("SSO login required")

// GetValidToken returns the cached SSO access token for the profile's SSO
// portal. A token with at least MinValidity left is returned without any
// network call. Otherwise, if a refresh token and an unexpired client
// registration are cached, the token is refreshed and re-cached. In all
// other cases an error wrapping ErrLoginRequired is returned.
func GetValidToken(ctx context.Context, p awsconfig.Profile) (Token, error) {
	return GetValidTokenFor(ctx, TargetForProfile(p))
}

// GetValidTokenFor is GetValidToken for an explicit login target.
func GetValidTokenFor(ctx context.Context, t Target) (Token, error) {
	tok, err := ReadToken(t)
	if err != nil || tok.AccessToken == "" {
		return Token{}, loginRequired(t, "no cached SSO token")
	}
	if time.Until(tok.Expiry()) >= MinValidity {
		return tok, nil
	}
	if tok.RefreshToken == "" || tok.ClientID == "" || tok.ClientSecret == "" {
		return Token{}, loginRequired(t, "SSO token expired")
	}
	if exp := parseTime(tok.RegistrationExpiresAt); !exp.IsZero() && time.Now().After(exp) {
		return Token{}, loginRequired(t, "SSO client registration expired")
	}
	refreshed, err := refresh(ctx, t, tok)
	if err != nil {
		return Token{}, loginRequired(t, "refreshing SSO token failed")
	}
	return refreshed, nil
}

func loginRequired(t Target, reason string) error {
	hint := "lieuwe login"
	if t.SessionName != "" {
		hint = "lieuwe login --session " + t.SessionName
	}
	return fmt.Errorf("%w: %s for %s; run `%s`", ErrLoginRequired, reason, t, hint)
}

func refresh(ctx context.Context, t Target, tok Token) (Token, error) {
	client := newClient(t.Region)
	out, err := client.CreateToken(ctx, &ssooidc.CreateTokenInput{
		ClientId:     aws.String(tok.ClientID),
		ClientSecret: aws.String(tok.ClientSecret),
		GrantType:    aws.String("refresh_token"),
		RefreshToken: aws.String(tok.RefreshToken),
	})
	if err != nil {
		return Token{}, err
	}
	newTok := tok
	newTok.AccessToken = aws.ToString(out.AccessToken)
	newTok.ExpiresAt = formatTime(time.Now().Add(time.Duration(out.ExpiresIn) * time.Second))
	if rt := aws.ToString(out.RefreshToken); rt != "" {
		newTok.RefreshToken = rt
	}
	if err := writeToken(t, newTok); err != nil {
		return Token{}, err
	}
	return newTok, nil
}

// newClient returns an SSO OIDC client for region. The OIDC operations used
// here are unauthenticated, so no AWS credentials or shared config are
// loaded.
func newClient(region string) *ssooidc.Client {
	return ssooidc.New(ssooidc.Options{Region: region})
}
