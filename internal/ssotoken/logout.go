package ssotoken

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sso"
	"github.com/sjoerdsantema/lieuwe/internal/paths"
)

// RevokeTimeout bounds the sso:Logout call made by Logout.
const RevokeTimeout = 5 * time.Second

// LogoutResult reports what Logout did.
type LogoutResult struct {
	// RemovedTokens is the number of token cache files deleted (0 when the
	// session was already logged out).
	RemovedTokens int
	// Revoked is true when the SSO portal confirmed the sign-out.
	Revoked bool
	// RevokeErr is the (non-fatal) error of the revoke call, if any.
	RevokeErr error
}

// Logout signs out of the target's SSO session. When revoke is true and a
// token is cached, the server-side session is invalidated with sso:Logout
// (bounded by RevokeTimeout); a failure there is only reported in
// RevokeErr and never prevents the local cleanup. Then the token cache file
// of the target is deleted, plus, for sso-session targets, the legacy
// start-URL-keyed file of the same start URL. No other files in the shared
// SSO cache dir are touched. Missing files are not an error.
func Logout(ctx context.Context, t Target, revoke bool) (LogoutResult, error) {
	var res LogoutResult

	files := []string{t.TokenPath()}
	if t.SessionName != "" && t.StartURL != "" {
		files = append(files, filepath.Join(paths.SSOCacheDir(), sha1Hex(t.StartURL)+".json"))
	}

	if revoke {
		revoked := map[string]bool{}
		for _, f := range files {
			tok, err := readTokenFile(f)
			if err != nil || tok.AccessToken == "" || revoked[tok.AccessToken] {
				continue
			}
			revoked[tok.AccessToken] = true
			region := tok.Region
			if region == "" {
				region = t.Region
			}
			if err := revokeToken(ctx, region, tok.AccessToken); err != nil {
				res.RevokeErr = err
			} else {
				res.Revoked = true
			}
		}
	}

	for _, f := range files {
		err := os.Remove(f)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return res, fmt.Errorf("removing SSO token cache %s: %w", f, err)
		}
		res.RemovedTokens++
	}
	return res, nil
}

func readTokenFile(path string) (Token, error) {
	var tok Token
	data, err := os.ReadFile(path)
	if err != nil {
		return tok, err
	}
	err = json.Unmarshal(data, &tok)
	return tok, err
}

func revokeToken(ctx context.Context, region, accessToken string) error {
	if region == "" {
		return fmt.Errorf("revoking SSO session: no SSO region known")
	}
	ctx, cancel := context.WithTimeout(ctx, RevokeTimeout)
	defer cancel()
	client := sso.New(sso.Options{Region: region})
	if _, err := client.Logout(ctx, &sso.LogoutInput{AccessToken: aws.String(accessToken)}); err != nil {
		return fmt.Errorf("revoking SSO session: %w", err)
	}
	return nil
}
