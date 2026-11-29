package shellrc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setup(t *testing.T, shell string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ZDOTDIR", "")
	t.Setenv("SHELL", "/bin/"+shell)
	return home
}

func TestInstallZshAppendsOnce(t *testing.T) {
	home := setup(t, "zsh")
	rcPath := filepath.Join(home, ".zshrc")
	if err := os.WriteFile(rcPath, []byte("export FOO=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := Detect()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Installed(); ok {
		t.Fatal("reported installed before Install")
	}
	for i := 0; i < 2; i++ {
		if err := r.Install(); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(rcPath)
	got := string(data)
	if !strings.HasPrefix(got, "export FOO=1\n\n# hodor") {
		t.Errorf("existing content not kept or separated:\n%s", got)
	}
	if n := strings.Count(got, `eval "$(command hodor init zsh)"`); n != 1 {
		t.Errorf("line appears %d times:\n%s", n, got)
	}
	if f, ok := r.Installed(); !ok || f != rcPath {
		t.Errorf("Installed() = %q, %v", f, ok)
	}
}

func TestBashKeepsExistingProfile(t *testing.T) {
	home := setup(t, "bash")
	profile := filepath.Join(home, ".profile")
	if err := os.WriteFile(profile, []byte("x=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := Detect()
	if err != nil {
		t.Fatal(err)
	}
	if r.Target != profile {
		t.Fatalf("Target = %s, want %s", r.Target, profile)
	}
	if err := r.Install(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".bash_profile")); err == nil {
		t.Error("created ~/.bash_profile, which would hide ~/.profile")
	}
}

func TestBashCreatesBashProfile(t *testing.T) {
	home := setup(t, "bash")
	r, err := Detect()
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Install(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(home, ".bash_profile"))
	if err != nil || !strings.HasPrefix(string(data), "# hodor") {
		t.Errorf("got %q, %v", data, err)
	}
}

func TestUnsupportedShell(t *testing.T) {
	setup(t, "fish")
	if _, err := Detect(); err == nil {
		t.Error("expected an error for fish")
	}
}
