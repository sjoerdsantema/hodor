package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/sjoerdsantema/hodor/internal/doctor"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"github.com/spf13/cobra"
)

var doctorJSON bool

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Check the hodor installation, AWS config, shell wrapper and SSO sessions",
	Long: `Check the hodor setup and print what to fix: the binary on PATH, the AWS
config and its SSO profiles and sessions, the shell wrapper line in your rc
file, cached SSO tokens, permissions of the files under ~/.hodor, EKS
entries in your kubeconfig that are not pinned to an existing profile, and
whether the (optional) AWS CLI is installed.

Only local files are read: no network calls are made and no login is
started. Token contents are never printed.

Output is one line per check on stderr (✓ ok, ! warning, ✗ failure) with a
"fix:" hint where needed, followed by a one-line verdict. --json prints
{"checks":[...],"ok":bool} to stdout.

Exit status: 1 when any check fails; warnings do not fail.`,
	Args: cobra.NoArgs,
	RunE: runDoctor,
}

func init() {
	doctorCmd.Flags().BoolVar(&doctorJSON, "json", false, "print the checks as JSON on stdout")
	rootCmd.AddCommand(doctorCmd)
}

func runDoctor(cmd *cobra.Command, args []string) error {
	checks := doctor.Run()
	failed := doctor.Failed(checks)

	if doctorJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		out := struct {
			Checks []doctor.Check `json:"checks"`
			OK     bool           `json:"ok"`
		}{checks, !failed}
		if err := enc.Encode(out); err != nil {
			return err
		}
	} else {
		printDoctor(os.Stderr, checks)
	}

	if failed {
		cmd.SilenceErrors = true
		return errSilent
	}
	return nil
}

// printDoctor writes the header, one line per check (plus a fix hint) and
// the verdict. Colour follows f; with colour off the text is plain.
func printDoctor(f *os.File, checks []doctor.Check) {
	st := ui.For(f)
	fmt.Fprintln(f, st.Heading(doctor.Header))
	for _, c := range checks {
		fmt.Fprintf(f, "%s %s: %s\n", statusStyle(st, c.Status)(symbol(c.Status)), st.Bold(c.Name), c.Message)
		if c.Fix != "" {
			fmt.Fprintf(f, "  %s %s\n", st.Dim("fix:"), fixText(st, c.Fix))
		}
	}
	status, text := doctor.Verdict(checks)
	fmt.Fprintln(f)
	fmt.Fprintln(f, statusStyle(st, status)(symbol(status)+" "+text))
}

// statusStyle returns the colour function for a status.
func statusStyle(st ui.Styles, s doctor.Status) func(string) string {
	switch s {
	case doctor.OK:
		return st.Success
	case doctor.Warn:
		return st.Warn
	default:
		return st.Error
	}
}

// fixText dims a fix hint and renders each `backticked` command (backticks
// included, so the plain text is unchanged) with Code.
func fixText(st ui.Styles, fix string) string {
	// An unmatched backtick: dim the whole hint and keep it literally.
	if strings.Count(fix, "`")%2 == 1 {
		return st.Dim(fix)
	}
	var b strings.Builder
	for i, part := range strings.Split(fix, "`") {
		switch {
		case i%2 == 1:
			b.WriteString(st.Code("`" + part + "`"))
		case part != "":
			b.WriteString(st.Dim(part))
		}
	}
	return b.String()
}

func symbol(s doctor.Status) string {
	switch s {
	case doctor.OK:
		return "✓"
	case doctor.Warn:
		return "!"
	default:
		return "✗"
	}
}
