package sync

import (
	"fmt"
	"io"
	"strings"

	"github.com/sjoerdsantema/hodor/internal/ui"
)

// PrintReport writes the human-readable sync summary for a run that found
// roles roles to w (normally stderr): a bold counts line, one line per
// change (+ added green, ~ updated amber, - removed red, = covered dim,
// > adopted Frost, ! skipped amber), stale profiles, source_profile warnings
// and a dim themed closing line. Colour follows w; other writers get plain
// text.
func PrintReport(w io.Writer, roles int, rep Report) {
	s := ui.ForWriter(w)
	fmt.Fprintln(w, s.Bold(fmt.Sprintf("%d roles found: %d added, %d updated, %d unchanged, %d removed, %d covered, %d adopted, %d skipped (name clash)",
		roles, len(rep.Added), len(rep.Updated), len(rep.Unchanged), len(rep.Removed), len(rep.Covered), len(rep.Adopted), len(rep.Clashes))))
	line := func(style func(string) string, text string) {
		fmt.Fprintf(w, "  %s\n", style(text))
	}
	for _, n := range rep.Added {
		line(s.Success, "+ "+n)
	}
	for _, n := range rep.Updated {
		line(s.Warn, "~ "+n)
	}
	for _, n := range rep.Removed {
		line(s.Error, "- "+n)
	}
	for _, c := range rep.Covered {
		line(s.Dim, fmt.Sprintf("= %s covered by %s", c.Name, c.By))
	}
	for _, a := range rep.Adopted {
		line(s.Info, fmt.Sprintf("> %s -> %s", a.Old, a.New))
	}
	for _, c := range rep.Clashes {
		line(s.Warn, fmt.Sprintf("! %s skipped: %s", c.Name, c.Reason))
	}
	if len(rep.Stale) > 0 {
		fmt.Fprintf(w, "%d managed profiles are no longer returned by SSO (kept; use --prune to remove): %s\n",
			len(rep.Stale), strings.Join(rep.Stale, ", "))
	}
	for _, r := range rep.References {
		fmt.Fprintf(w, "warning: source_profile of %s; update it to the new name\n", r)
	}
	fmt.Fprintln(w, s.Dim(closingLine(rep)))
}

// closingLine is the themed last line of the report.
func closingLine(rep Report) string {
	changed := rep.Changed || len(rep.Added)+len(rep.Updated)+len(rep.Removed)+len(rep.Adopted) > 0
	if !changed {
		return "All doors accounted for."
	}
	if len(rep.Added) == 1 {
		return "Bran saw 1 new door."
	}
	return fmt.Sprintf("Bran saw %d new doors.", len(rep.Added))
}
