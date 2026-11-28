package ui

// Event names a moment in hodor that gets a themed tagline.
type Event string

// Events with a tagline.
const (
	EventAssume      Event = "assume"
	EventProfileOnly Event = "profile-only"
	EventUnset       Event = "unset"
	EventConsole     Event = "console"
	EventAlias       Event = "alias"
	EventLogout      Event = "logout"
	// Credential validity states (status validity row, expiry warning).
	EventFresh    Event = "fresh"
	EventExpiring Event = "expiring"
	EventExpired  Event = "expired"
	// No active profile in `hodor status`.
	EventIdle Event = "idle"
)

// Taglines maps each event to its short Hodor-flavoured phrase. It is the one
// place for these phrases; later stories add their events here.
var Taglines = map[Event]string{
	EventAssume:      "Hodor holds the door.",
	EventProfileOnly: "Hodor props the door open.",
	EventUnset:       "Hodor let go of the door.",
	EventConsole:     "a raven carried you to the console.",
	EventAlias:       "another door to Winterfell.",
	EventLogout:      "the door is shut.",
	EventFresh:       "the door holds",
	EventExpiring:    "winter is coming",
	EventExpired:     "the door has fallen",
	EventIdle:        "Hodor is just standing around.",
}

// Tagline returns the phrase for e, or "" when e has none.
func Tagline(e Event) string { return Taglines[e] }

// Tagline renders " · <phrase>" in Ash for e, or "" when e has none.
func (s Styles) Tagline(e Event) string {
	t := Tagline(e)
	if t == "" {
		return ""
	}
	return s.Dim(" · " + t)
}

// Wink renders the stderr tagline suffix for e: " · <phrase>" in Ash.
func Wink(e Event) string { return Stderr().Tagline(e) }

// DoorQuotes are the one-liners `hodor hold-the-door --quote` picks from.
var DoorQuotes = []string{
	"Hodor has one word and one job: hold the door between your shell and AWS.",
	"A raven from the SSO portal: your token is fresh, and the door holds.",
	"Bran warged into a role for an hour. Hodor kept the door shut behind him.",
	"What is dead may never die, but an expired session token stays dead. Run `hodor login`.",
	"The Wall keeps the White Walkers out; the Keychain keeps your credentials in.",
	"Every account has its own door, and Hodor knows the way to each one.",
	"The old gods watch from the weirwood; hodor watches your credential expiry.",
	"In the North we use least privilege. ReadOnly first, AdministratorAccess when winter comes.",
	"A Lannister always pays his debts. Hodor always unsets his credentials: `hodor -u`.",
	"Winterfell has many gates, but only one sso-session.",
}
