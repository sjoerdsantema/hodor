package kubeconfig

import (
	"strings"
	"testing"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
)

const input = `apiVersion: v1
clusters:
- cluster:
    server: https://example.eks.amazonaws.com
  name: arn:aws:eks:eu-central-1:111111111111:cluster/dev
kind: Config
users:
- name: dev
  user:
    exec:
      apiVersion: client.authentication.k8s.io/v1beta1
      args:
      - --region
      - eu-central-1
      - eks
      - get-token
      - --cluster-name
      - dev
      - --output
      - json
      command: aws
      env:
      - name: AWS_PROFILE
        value: dev.Admin.111111111111
      interactiveMode: IfAvailable
      provideClusterInfo: false
- name: keep-other-env
  user:
    exec:
      apiVersion: client.authentication.k8s.io/v1beta1
      args:
      - eks
      - get-token
      - --cluster-name
      - prod
      command: /usr/local/bin/aws
      env:
      - name: FOO
        value: bar
      - name: AWS_PROFILE
        value: prod.Admin.222222222222
- name: pinned
  user:
    exec:
      args:
      - --profile
      - x
      - eks
      - get-token
      command: aws
- name: bare
  user:
    exec:
      args:
      - eks
      - get-token
      command: aws
- name: token
  user:
    token: abc
`

func TestPin(t *testing.T) {
	out, rep, err := Pin([]byte(input), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Changed {
		t.Fatal("expected a change")
	}
	got := string(out)

	for _, want := range []string{
		"      args:\n      - --profile\n      - dev.Admin.111111111111\n      - --region\n",
		"      command: aws\n      interactiveMode: IfAvailable\n",
		"      args:\n      - --profile\n      - prod.Admin.222222222222\n      - eks\n",
		"      env:\n      - name: FOO\n        value: bar\n- name: pinned\n",
		"- name: token\n  user:\n    token: abc\n",
		"clusters:\n- cluster:\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q\n---\n%s", want, got)
		}
	}
	if strings.Contains(got, "AWS_PROFILE") {
		t.Errorf("AWS_PROFILE env left behind:\n%s", got)
	}

	wantStatus := map[string]Status{"dev": Pinned, "keep-other-env": Pinned, "pinned": AlreadyPinned, "bare": NoProfile}
	if len(rep.Entries) != len(wantStatus) {
		t.Fatalf("entries = %+v", rep.Entries)
	}
	for _, e := range rep.Entries {
		if e.Status != wantStatus[e.User] {
			t.Errorf("%s: status %v, want %v", e.User, e.Status, wantStatus[e.User])
		}
	}

	again, rep2, err := Pin(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Changed || string(again) != got {
		t.Error("second run is not a no-op")
	}
}

func TestPinNoUsers(t *testing.T) {
	in := "apiVersion: v1\nkind: Config\n"
	out, rep, err := Pin([]byte(in), nil)
	if err != nil || rep.Changed || string(out) != in {
		t.Fatalf("got %q %+v %v", out, rep, err)
	}
}

func TestPinRemap(t *testing.T) {
	resolve := MatchProfile([]awsconfig.Profile{
		{Name: "dev/Admin-111111111111", AccountID: "111111111111", RoleName: "Admin"},
		{Name: "dev/ReadOnly-111111111111", AccountID: "111111111111", RoleName: "ReadOnly"},
		{Name: "prod.Admin.222222222222", AccountID: "222222222222", RoleName: "Admin"},
	})
	out, rep, err := Pin([]byte(input), resolve)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "      - --profile\n      - dev/Admin-111111111111\n") {
		t.Errorf("dev not remapped:\n%s", out)
	}
	e := rep.Entries[0]
	if e.Status != Remapped || e.From != "dev.Admin.111111111111" || e.Profile != "dev/Admin-111111111111" {
		t.Errorf("entry = %+v", e)
	}
	if rep.Entries[1].Status != Pinned || rep.Entries[1].Profile != "prod.Admin.222222222222" {
		t.Errorf("existing profile changed: %+v", rep.Entries[1])
	}
}

func TestMatchProfile(t *testing.T) {
	r := MatchProfile([]awsconfig.Profile{
		{Name: "a/Admin-111111111111", AccountID: "111111111111", RoleName: "Admin"},
		{Name: "a/SRAdmin-111111111111", AccountID: "111111111111", RoleName: "SRAdmin"},
		{Name: "b/Admin-222222222222", AccountID: "222222222222", RoleName: "Admin"},
		{Name: "b-copy/Admin-222222222222", AccountID: "222222222222", RoleName: "Admin"},
	})
	for in, want := range map[string]string{
		"a.Admin.111111111111":   "a/Admin-111111111111", // not SRAdmin: whole tokens only
		"a.SRAdmin.111111111111": "a/SRAdmin-111111111111",
		"a/Admin-111111111111":   "a/Admin-111111111111",
		"b.Admin.222222222222":   "", // ambiguous
		"c.Admin.333333333333":   "", // unknown
	} {
		got, ok := r(in)
		if got != want || ok != (want != "") {
			t.Errorf("%s: got %q %v, want %q", in, got, ok, want)
		}
	}
}
