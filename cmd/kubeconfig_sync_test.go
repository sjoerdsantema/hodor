package cmd

import (
	"testing"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
)

func TestPickSyncProfiles(t *testing.T) {
	profiles := []awsconfig.Profile{
		{Name: "dev/Admin-1", AccountID: "1", RoleName: "Admin"},
		{Name: "dev/ReadOnly-1", AccountID: "1", RoleName: "ReadOnly"},
		{Name: "prod/ReadOnly-2", AccountID: "2", RoleName: "ReadOnly"},
		{Name: "test/Dev-3", AccountID: "3", RoleName: "Dev"},
	}
	names := func(ps []awsconfig.Profile) []string {
		var out []string
		for _, p := range ps {
			out = append(out, p.Name)
		}
		return out
	}

	chosen, amb := pickSyncProfiles(profiles, "", nil)
	if got := names(chosen); len(got) != 2 || got[0] != "prod/ReadOnly-2" || got[1] != "test/Dev-3" {
		t.Errorf("no roles: chosen %v", got)
	}
	if len(amb) != 1 || amb[0].account != "dev (1)" || len(amb[0].roles) != 2 {
		t.Errorf("no roles: ambiguous %+v", amb)
	}

	chosen, amb = pickSyncProfiles(profiles, "", []string{"admin", "ReadOnly"})
	if got := names(chosen); len(got) != 2 || got[0] != "dev/Admin-1" || got[1] != "prod/ReadOnly-2" || len(amb) != 0 {
		t.Errorf("roles: chosen %v ambiguous %+v", got, amb)
	}

	chosen, _ = pickSyncProfiles(profiles, "PROD", nil)
	if got := names(chosen); len(got) != 1 || got[0] != "prod/ReadOnly-2" {
		t.Errorf("filter: chosen %v", got)
	}
}
