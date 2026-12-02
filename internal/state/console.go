package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/sjoerdsantema/hodor/internal/paths"
)

// ConsoleSessionMargin is how long before its recorded expiry a console
// session stops counting as valid, so hodor signs in again rather than open
// a session that is about to end.
const ConsoleSessionMargin = time.Minute

// consoleSession is a console sign-in made in a profile's isolated browser
// profile. The browser keeps the session; hodor only remembers until when
// it is valid and for which role.
type consoleSession struct {
	AccountID string    `json:"account_id"`
	RoleName  string    `json:"role_name"`
	Expires   time.Time `json:"expires"`
}

// ConsoleSessionsPath returns the file with the isolated console sessions.
func ConsoleSessionsPath() string {
	return filepath.Join(paths.HodorHome(), "console-sessions.json")
}

func loadConsoleSessions() map[string]consoleSession {
	m := map[string]consoleSession{}
	b, err := os.ReadFile(ConsoleSessionsPath())
	if err != nil {
		return m
	}
	if json.Unmarshal(b, &m) != nil {
		return map[string]consoleSession{}
	}
	return m
}

// ConsoleSession returns until when the isolated console session of profile
// is valid, and whether it is: recorded for the same account and role, and
// more than ConsoleSessionMargin from its expiry. A missing or unreadable
// file means no session.
func ConsoleSession(profile, accountID, roleName string, now time.Time) (time.Time, bool) {
	s, ok := loadConsoleSessions()[profile]
	if !ok || s.AccountID != accountID || s.RoleName != roleName || !now.Add(ConsoleSessionMargin).Before(s.Expires) {
		return time.Time{}, false
	}
	return s.Expires, true
}

// RecordConsoleSession remembers a console sign-in in profile's isolated
// browser profile that is valid until expires. Expired entries are dropped.
func RecordConsoleSession(profile, accountID, roleName string, expires, now time.Time) error {
	m := loadConsoleSessions()
	for name, s := range m {
		if !now.Before(s.Expires) {
			delete(m, name)
		}
	}
	m[profile] = consoleSession{AccountID: accountID, RoleName: roleName, Expires: expires.UTC()}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(ConsoleSessionsPath(), append(b, '\n'))
}
