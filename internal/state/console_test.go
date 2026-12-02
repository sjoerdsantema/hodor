package state

import (
	"testing"
	"time"
)

func TestConsoleSession(t *testing.T) {
	t.Setenv("HODOR_HOME", t.TempDir())
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

	if _, ok := ConsoleSession("dev", "111", "Admin", now); ok {
		t.Fatal("session without a file")
	}
	if err := RecordConsoleSession("dev", "111", "Admin", now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	if exp, ok := ConsoleSession("dev", "111", "Admin", now); !ok || !exp.Equal(now.Add(time.Hour)) {
		t.Errorf("valid session: %v %v", exp, ok)
	}
	if _, ok := ConsoleSession("dev", "111", "ReadOnly", now); ok {
		t.Error("other role counts as the same session")
	}
	if _, ok := ConsoleSession("dev", "111", "Admin", now.Add(time.Hour-ConsoleSessionMargin)); ok {
		t.Error("session inside the margin counts as valid")
	}

	// Recording another profile later drops the expired one.
	later := now.Add(2 * time.Hour)
	if err := RecordConsoleSession("prod", "222", "Admin", later.Add(time.Hour), later); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadConsoleSessions()["dev"]; ok {
		t.Error("expired session kept")
	}
}
