package console

import (
	"net/url"
	"testing"
)

func TestLogoutURL(t *testing.T) {
	u, err := url.Parse(LogoutURL)
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "signin.aws.amazon.com" || u.Query().Get("Action") != "logout" {
		t.Fatalf("unexpected logout URL %q", LogoutURL)
	}
}
