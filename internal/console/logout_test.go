package console

import (
	"net/url"
	"testing"
)

func TestBuildLogoutURLRedirectsToLogin(t *testing.T) {
	login := BuildLoginURL("tok", "https://eu-central-1.console.aws.amazon.com/s3/home?region=eu-central-1")
	u, err := url.Parse(BuildLogoutURL(login))
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Scheme + "://" + u.Host + u.Path; got != LogoutEndpoint {
		t.Fatalf("endpoint = %q, want %q", got, LogoutEndpoint)
	}
	q := u.Query()
	if q.Get("Action") != "logout" {
		t.Fatalf("Action = %q, want logout", q.Get("Action"))
	}
	if q.Get("redirect_uri") != login {
		t.Fatalf("redirect_uri = %q, want the login URL", q.Get("redirect_uri"))
	}
}
