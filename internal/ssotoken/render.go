package ssotoken

import (
	"fmt"
	"strings"
	"time"

	"github.com/sjoerdsantema/hodor/internal/ui"
)

// Notes shown in the device-code box above the verification URL.
const (
	NoteNoBrowser     = "Open this URL in a browser and approve the request:"
	NoteOpened        = "Opened your browser; if it did not open, visit:"
	noteCouldNotOpenF = "Could not open a browser (%v). Open this URL and approve the request:"
)

// Waiting and success texts of the login flow.
const (
	WaitingText = "Hodor is holding the door while you approve in your browser…"
	successF    = "✓ Logged in; SSO session valid until %s · Hodor!"
)

// RenderDeviceCode returns the 'Hold the door!' box for the device-code
// login, styled for stderr: title, target, the verification code (bold,
// letter-spaced), the note and the URL on its own unwrapped line. It
// performs no I/O.
func RenderDeviceCode(target, code, url, note string) string {
	return renderDeviceCode(ui.Stderr(), target, code, url, note)
}

func renderDeviceCode(s ui.Styles, target, code, url, note string) string {
	lines := []string{
		s.Title("🚪 Hold the door!"),
		"",
		"Logging in to " + target,
		"",
		"Verification code:",
		"",
		"    " + s.BigCode(spaced(code)),
		"",
		note,
		s.Link(url),
	}
	return s.Box(strings.Join(lines, "\n"))
}

// spaced puts a space between the characters of code so it reads easily.
func spaced(code string) string {
	return strings.Join(strings.Split(code, ""), " ")
}

// RenderWaiting returns the dim waiting line, styled for stderr.
func RenderWaiting() string { return ui.Stderr().Dim(WaitingText) }

// RenderLoggedIn returns the green success line for a session valid until
// expiry, styled for stderr.
func RenderLoggedIn(expiry time.Time) string { return renderLoggedIn(ui.Stderr(), expiry) }

func renderLoggedIn(s ui.Styles, expiry time.Time) string {
	return s.Success(fmt.Sprintf(successF, expiry.Local().Format("2006-01-02 15:04")))
}
