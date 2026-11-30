// Package console builds AWS console sign-in URLs from temporary role
// credentials using the AWS federation endpoint.
//
// The URL-building functions are pure; only SigninToken talks to the network.
// Credentials and sign-in tokens are secrets: errors returned by this package
// never contain them (or the request URL, which embeds them).
package console

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

// FederationEndpoint is the AWS sign-in federation endpoint.
const FederationEndpoint = "https://signin.aws.amazon.com/federation"

// Issuer is shown by AWS as the origin of the console session.
const Issuer = "hodor"

// DefaultService is the console home page.
const DefaultService = "console"

// RequestTimeout bounds the getSigninToken call.
const RequestTimeout = 15 * time.Second

// Credentials are temporary role credentials.
type Credentials struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
}

var (
	serviceRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	regionRe  = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]+$`)
)

// BuildDestination returns the console URL for service in region, e.g.
// https://eu-central-1.console.aws.amazon.com/s3/home?region=eu-central-1.
// service is a shorthand (s3, ddb, kms, vpc, ...; see ResolveService) or a
// console path name. An empty service means the console home page. Global
// consoles (iam, route53, ...) use console.aws.amazon.com.
func BuildDestination(region, service string) (string, error) {
	s, ok := ResolveService(service)
	if !ok {
		return "", fmt.Errorf("invalid service %q (use a shorthand such as s3, ddb, kms, vpc, or the console path name)", service)
	}
	if region == "" {
		return "", errors.New("no region: pass --region or set region in the profile")
	}
	if !regionRe.MatchString(region) {
		return "", fmt.Errorf("invalid region %q", region)
	}
	host := region + ".console.aws.amazon.com"
	if s.Global {
		host = "console.aws.amazon.com"
	}
	q := url.Values{"region": {region}}
	dest := fmt.Sprintf("https://%s/%s?%s", host, s.Path, q.Encode())
	if s.Fragment != "" {
		dest += "#" + s.Fragment
	}
	return dest, nil
}

// BuildSigninTokenURL returns the getSigninToken request URL. It contains
// the credentials: never log it. sessionDuration is only sent when > 0
// (AWS rejects it for role session credentials, such as SSO role creds).
func BuildSigninTokenURL(c Credentials, sessionDuration time.Duration) (string, error) {
	session, err := json.Marshal(struct {
		SessionID    string `json:"sessionId"`
		SessionKey   string `json:"sessionKey"`
		SessionToken string `json:"sessionToken"`
	}{c.AccessKeyID, c.SecretAccessKey, c.SessionToken})
	if err != nil {
		return "", err
	}
	q := url.Values{
		"Action":  {"getSigninToken"},
		"Session": {string(session)},
	}
	if sessionDuration > 0 {
		q.Set("SessionDuration", fmt.Sprintf("%d", int(sessionDuration.Seconds())))
	}
	return FederationEndpoint + "?" + q.Encode(), nil
}

// BuildLoginURL returns the federation login URL that signs the browser in
// with token and redirects to destination. It contains the sign-in token:
// never log it.
func BuildLoginURL(token, destination string) string {
	q := url.Values{
		"Action":      {"login"},
		"Issuer":      {Issuer},
		"Destination": {destination},
		"SigninToken": {token},
	}
	return FederationEndpoint + "?" + q.Encode()
}

// LogoutEndpoint ends the browser's current console session.
const LogoutEndpoint = "https://signin.aws.amazon.com/oauth"

// BuildLogoutURL returns a URL that first signs the browser out of any
// existing console session and then redirects to next. AWS refuses a
// federation login while another console session is active ("You must
// first log out before logging into a different AWS account"), so login URLs
// are routed through it. next usually contains a sign-in token: never log
// the result.
func BuildLogoutURL(next string) string {
	q := url.Values{
		"Action":       {"logout"},
		"redirect_uri": {next},
	}
	return LogoutEndpoint + "?" + q.Encode()
}

// SigninToken exchanges credentials for a console sign-in token. A nil
// client uses a default client with RequestTimeout.
func SigninToken(ctx context.Context, client *http.Client, c Credentials) (string, error) {
	if c.AccessKeyID == "" || c.SecretAccessKey == "" || c.SessionToken == "" {
		return "", errors.New("console sign-in needs temporary credentials with a session token")
	}
	reqURL, err := BuildSigninTokenURL(c, 0)
	if err != nil {
		return "", err
	}
	if client == nil {
		client = &http.Client{Timeout: RequestTimeout}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return "", errors.New("federation request: could not build request")
	}
	resp, err := client.Do(req)
	if err != nil {
		// *url.Error embeds the request URL (with the credentials): unwrap it.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", fmt.Errorf("federation request to %s failed: %v", FederationEndpoint, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", fmt.Errorf("federation response from %s: %v", FederationEndpoint, err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("federation endpoint %s returned %s (the role credentials may be expired or invalid)",
			FederationEndpoint, resp.Status)
	}
	var out struct {
		SigninToken string
	}
	if err := json.Unmarshal(body, &out); err != nil || out.SigninToken == "" {
		return "", fmt.Errorf("federation endpoint %s returned an unexpected response", FederationEndpoint)
	}
	return out.SigninToken, nil
}

// LoginURL fetches a sign-in token and returns the console login URL for
// service in region. The URL signs out of any existing console session
// first, so it works when the browser is already signed in.
func LoginURL(ctx context.Context, c Credentials, region, service string) (string, error) {
	dest, err := BuildDestination(region, service)
	if err != nil {
		return "", err
	}
	token, err := SigninToken(ctx, nil, c)
	if err != nil {
		return "", err
	}
	return BuildLogoutURL(BuildLoginURL(token, dest)), nil
}
