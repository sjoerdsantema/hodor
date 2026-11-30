package doctor

import (
	"fmt"
	"os"
	"strings"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/kubeconfig"
)

// checkKubeconfig reports EKS exec users that kubectl would authenticate
// with the shell's active credentials instead of their own profile: entries
// still using an AWS_PROFILE env var, entries pinned to a profile that is
// not in the AWS config, and entries without any profile.
func checkKubeconfig(profiles []awsconfig.Profile) Check {
	c := Check{Name: "kubeconfig", Status: OK}
	known := map[string]bool{}
	for _, p := range profiles {
		known[p.Name] = true
	}

	var total, unpinned, missing, noProfile int
	var files []string
	for _, path := range kubeconfig.Paths("") {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			c.Status, c.Message = Warn, err.Error()
			return c
		}
		files = append(files, path)
		// No resolver: report the file as it is, not as it would be.
		_, rep, err := kubeconfig.Pin(data, nil)
		if err != nil {
			c.Status, c.Message = Warn, err.Error()
			return c
		}
		for _, e := range rep.Entries {
			total++
			switch {
			case e.Status == kubeconfig.NoProfile:
				noProfile++
			case !known[e.Profile]:
				missing++
			case e.Status == kubeconfig.Pinned: // would be pinned: still an env var
				unpinned++
			}
		}
	}
	switch {
	case len(files) == 0:
		c.Message = "no kubeconfig"
		return c
	case total == 0:
		c.Message = "no EKS (aws eks get-token) users in " + strings.Join(files, ", ")
		return c
	}

	var problems []string
	if unpinned > 0 {
		problems = append(problems, fmt.Sprintf("%d use an AWS_PROFILE env var, which hodor's active credentials override", unpinned))
	}
	if missing > 0 {
		problems = append(problems, fmt.Sprintf("%d point at a profile missing from the AWS config", missing))
	}
	if noProfile > 0 {
		problems = append(problems, fmt.Sprintf("%d have no profile and use the shell's credentials", noProfile))
	}
	if len(problems) == 0 {
		c.Message = fmt.Sprintf("%d EKS users pinned to a profile", total)
		return c
	}
	c.Status = Warn
	c.Message = fmt.Sprintf("of %d EKS users, %s", total, strings.Join(problems, "; "))
	c.Fix = "run `hodor kubeconfig` to pin and remap them; re-add the rest with `hodor kubeconfig add`"
	return c
}
