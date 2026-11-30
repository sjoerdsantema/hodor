package kubeconfig

import (
	"strings"
	"testing"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
)

var testCluster = Cluster{
	ARN:      "arn:aws:eks:eu-west-1:111111111111:cluster/dev",
	Name:     "dev",
	Region:   "eu-west-1",
	Endpoint: "https://ABC.gr7.eu-west-1.eks.amazonaws.com",
	CAData:   "Q0E=",
	Profile:  "acme/Admin-111111111111",
}

func TestUpsertNewFile(t *testing.T) {
	c := testCluster
	c.Context = "dev"
	out, name, err := Upsert(nil, c, true)
	if err != nil {
		t.Fatal(err)
	}
	if name != "dev" {
		t.Errorf("context = %q", name)
	}
	got := string(out)
	for _, want := range []string{
		"clusters:\n- cluster:\n    certificate-authority-data: Q0E=\n    server: https://ABC.gr7.eu-west-1.eks.amazonaws.com\n  name: arn:aws:eks:eu-west-1:111111111111:cluster/dev\n",
		"contexts:\n- context:\n    cluster: arn:aws:eks:eu-west-1:111111111111:cluster/dev\n    user: arn:aws:eks:eu-west-1:111111111111:cluster/dev\n  name: dev\n",
		"current-context: dev\n",
		"      args:\n      - --profile\n      - acme/Admin-111111111111\n      - --region\n      - eu-west-1\n      - eks\n      - get-token\n      - --cluster-name\n      - dev\n",
		"      command: aws\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q\n---\n%s", want, got)
		}
	}
	if !Has(out, testCluster.ARN, "") || !Has(out, "x", testCluster.Endpoint) || Has(out, "x", "y") {
		t.Error("Has is wrong")
	}

	// The new entry is already pinned.
	_, rep, err := Pin(out, nil)
	if err != nil || rep.Changed || len(rep.Entries) != 1 || rep.Entries[0].Status != AlreadyPinned {
		t.Errorf("Pin after Upsert: %+v %v", rep, err)
	}
}

func TestUpsertReplacesAndKeepsOthers(t *testing.T) {
	first, _, err := Upsert([]byte(input), testCluster, false)
	if err != nil {
		t.Fatal(err)
	}
	c := testCluster
	c.Profile = "acme/ReadOnly-111111111111"
	out, name, err := Upsert(first, c, false)
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	if name != testCluster.ARN {
		t.Errorf("default context name = %q", name)
	}
	if strings.Count(got, "name: "+testCluster.ARN) != 3 {
		t.Errorf("want one cluster, user and context entry:\n%s", got)
	}
	if strings.Contains(got, "acme/Admin-111111111111") || !strings.Contains(got, "acme/ReadOnly-111111111111") {
		t.Errorf("user not replaced:\n%s", got)
	}
	if !strings.Contains(got, "- name: keep-other-env\n") || !strings.Contains(got, "token: abc") {
		t.Errorf("existing entries lost:\n%s", got)
	}
	if strings.Contains(got, "current-context") {
		t.Errorf("current-context set without use:\n%s", got)
	}
}

func TestPinRemapsPinnedProfile(t *testing.T) {
	resolve := MatchProfile([]awsconfig.Profile{{Name: "x/Admin-111111111111", AccountID: "111111111111", RoleName: "Admin"}})
	in := strings.Replace(input, "      - --profile\n      - x\n", "      - --profile=old.Admin.111111111111\n", 1)
	out, rep, err := Pin([]byte(in), resolve)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "      - --profile=x/Admin-111111111111\n") {
		t.Errorf("pinned profile not remapped:\n%s", out)
	}
	var found bool
	for _, e := range rep.Entries {
		if e.User == "pinned" {
			found = e.Status == Remapped && e.From == "old.Admin.111111111111"
		}
	}
	if !found {
		t.Errorf("entries = %+v", rep.Entries)
	}
}
