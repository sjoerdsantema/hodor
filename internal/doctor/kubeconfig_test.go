package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
)

func user(name, profileArgs, env string) string {
	return "- name: " + name + "\n  user:\n    exec:\n      args:\n" + profileArgs +
		"      - eks\n      - get-token\n      command: aws\n" + env
}

func TestCheckKubeconfig(t *testing.T) {
	profiles := []awsconfig.Profile{{Name: "a/Admin-111111111111", AccountID: "111111111111", RoleName: "Admin"}}
	pinned := user("ok", "      - --profile\n      - a/Admin-111111111111\n", "")
	envVar := user("env", "", "      env:\n      - name: AWS_PROFILE\n        value: a/Admin-111111111111\n")
	gone := user("gone", "      - --profile\n      - old.Admin.111111111111\n", "")
	bare := user("bare", "", "")

	for _, tc := range []struct {
		name, users string
		status      Status
		msg         []string
	}{
		{"all pinned", pinned, OK, []string{"1 EKS users pinned"}},
		{"env var", pinned + envVar, Warn, []string{"of 2 EKS users", "1 use an AWS_PROFILE env var"}},
		{"missing", gone, Warn, []string{"1 point at a profile missing"}},
		{"no profile", bare, Warn, []string{"1 have no profile"}},
		{"no eks", "- name: t\n  user:\n    token: x\n", OK, []string{"no EKS"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config")
			if err := os.WriteFile(path, []byte("apiVersion: v1\nkind: Config\nusers:\n"+tc.users), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("KUBECONFIG", path)
			c := checkKubeconfig(profiles)
			if c.Status != tc.status {
				t.Errorf("status %s, want %s (%s)", c.Status, tc.status, c.Message)
			}
			for _, m := range tc.msg {
				if !strings.Contains(c.Message, m) {
					t.Errorf("message %q lacks %q", c.Message, m)
				}
			}
			if (c.Status == Warn) != (c.Fix != "") {
				t.Errorf("fix %q for status %s", c.Fix, c.Status)
			}
		})
	}

	t.Run("no file", func(t *testing.T) {
		t.Setenv("KUBECONFIG", filepath.Join(t.TempDir(), "nope"))
		t.Setenv("HOME", t.TempDir())
		if c := checkKubeconfig(profiles); c.Status != OK || c.Message != "no kubeconfig" {
			t.Errorf("%+v", c)
		}
	})
}
