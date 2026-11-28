// Package status describes the hodor profile that is active in the current
// shell. It only looks at environment variables, so it is cheap enough to run
// from a shell prompt.
package status

import (
	"fmt"
	"strings"
	"time"

	"github.com/sjoerdsantema/hodor/internal/shellenv"
	"github.com/sjoerdsantema/hodor/internal/ui"
)

// Info is the state exported into the shell by the assume path.
type Info struct {
	Profile string
	Region  string
	// Expiration is zero when the shell holds no static credentials (for
	// example after `hodor --profile-only`) or the value is unparseable.
	Expiration time.Time
	// Filled in from the AWS config when available.
	AccountID   string
	AccountName string
	RoleName    string
}

// Active reports whether a hodor profile is active.
func (i Info) Active() bool { return i.Profile != "" }

// HasExpiration reports whether the expiration time is known.
func (i Info) HasExpiration() bool { return !i.Expiration.IsZero() }

// Remaining is the time left until expiration (negative once expired).
func (i Info) Remaining(now time.Time) time.Duration { return i.Expiration.Sub(now) }

// Expired reports whether known credentials have expired.
func (i Info) Expired(now time.Time) bool {
	return i.HasExpiration() && !i.Expiration.After(now)
}

// FromEnv reads the active profile from the environment via getenv.
func FromEnv(getenv func(string) string) Info {
	info := Info{
		Profile: getenv(shellenv.ActiveProfile),
		Region:  getenv(shellenv.Region),
	}
	if info.Region == "" {
		info.Region = getenv(shellenv.DefaultRegion)
	}
	if v := getenv(shellenv.Expiration); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			info.Expiration = t
		}
	}
	return info
}

// Prompt renders the compact prompt segment: `<profile>`, `<profile>|<N>m`
// or `<profile>|expired`, without a trailing newline. It is "" when no
// profile is active.
func Prompt(i Info, now time.Time) string {
	if !i.Active() {
		return ""
	}
	if !i.HasExpiration() {
		return i.Profile
	}
	if i.Expired(now) {
		return i.Profile + "|expired"
	}
	return fmt.Sprintf("%s|%dm", i.Profile, int(i.Remaining(now)/time.Minute))
}

// ExpiryText renders `expires 18:42 (in 37m)` or `EXPIRED 12m ago` (local
// time), or a note when the shell holds no static credentials.
func ExpiryText(i Info, now time.Time) string {
	if !i.HasExpiration() {
		return "no static credentials (SDKs use the profile's SSO settings)"
	}
	left := i.Remaining(now)
	if left <= 0 {
		return "EXPIRED " + shellenv.ShortDuration(-left) + " ago"
	}
	return fmt.Sprintf("expires %s (in %s)", i.Expiration.Local().Format("15:04"), shellenv.ShortDuration(left))
}

// Validity classifies credentials for colouring: ui.EventFresh when at least
// threshold is left, ui.EventExpiring when less, ui.EventExpired once expired,
// and "" when the expiration is unknown.
func Validity(i Info, now time.Time, threshold time.Duration) ui.Event {
	switch {
	case !i.HasExpiration():
		return ""
	case i.Expired(now):
		return ui.EventExpired
	case i.Remaining(now) < threshold:
		return ui.EventExpiring
	default:
		return ui.EventFresh
	}
}

// Human renders the multi-line default output with s (dim labels, coloured
// profile/account/region/validity; plain when s has colour off). threshold is
// the remaining validity below which the validity row turns amber. Machine
// output (Prompt, ToJSON) never goes through here.
func Human(i Info, now time.Time, s ui.Styles, threshold time.Duration) string {
	var b strings.Builder
	row := func(k, v string, style func(string) string) {
		if v == "" {
			v = "-"
		} else if style != nil {
			v = style(v)
		}
		// Pad before styling so escapes do not break the alignment.
		fmt.Fprintf(&b, "%s %s\n", s.Dim(fmt.Sprintf("%-9s", k+":")), v)
	}
	account := i.AccountID
	if i.AccountName != "" {
		if account == "" {
			account = i.AccountName
		} else {
			account += " (" + i.AccountName + ")"
		}
	}
	row("profile", i.Profile, s.Profile)
	row("account", account, s.Bold)
	row("role", i.RoleName, nil)
	row("region", i.Region, s.Bold)

	validity := ExpiryText(i, now)
	switch state := Validity(i, now, threshold); state {
	case ui.EventFresh:
		validity = s.Success(validity) + s.Tagline(state)
	case ui.EventExpiring:
		validity = s.Warn(validity) + s.Tagline(state)
	case ui.EventExpired:
		validity = s.Error(validity) + s.Tagline(state)
	}
	row("validity", validity, nil)
	return b.String()
}

// JSON is the --json document for an active profile. Pointer fields are
// null when unknown; RemainingSeconds is negative once expired.
type JSON struct {
	Profile          string  `json:"profile"`
	AccountID        *string `json:"account_id"`
	Role             *string `json:"role"`
	Region           *string `json:"region"`
	Expiration       *string `json:"expiration"`
	Expired          bool    `json:"expired"`
	RemainingSeconds *int64  `json:"remaining_seconds"`
}

// ToJSON builds the --json document; {"profile":null} when no profile is
// active.
func ToJSON(i Info, now time.Time) any {
	if !i.Active() {
		return map[string]any{"profile": nil}
	}
	str := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	out := JSON{
		Profile:   i.Profile,
		AccountID: str(i.AccountID),
		Role:      str(i.RoleName),
		Region:    str(i.Region),
		Expired:   i.Expired(now),
	}
	if i.HasExpiration() {
		out.Expiration = str(i.Expiration.UTC().Format(time.RFC3339))
		secs := int64(i.Remaining(now) / time.Second)
		out.RemainingSeconds = &secs
	}
	return out
}
