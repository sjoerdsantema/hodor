package ui

import (
	"fmt"
	"io"
	"os"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// UnknownProfileHint is the dim hint printed under an unknown-profile error.
const UnknownProfileHint = "Hodor? Hodor looked behind every door. Run `hodor profiles` or `hodor sync`."

// ConsoleSignoutHint is the dim hint printed after opening the console in a
// shared browser profile.
const ConsoleSignoutHint = "Opening the console signs this browser out of any other AWS console session first. Use --isolate (chrome, brave, edge) to keep accounts open side by side."

// IsolationHint is the dim hint printed after assuming a role while browser
// isolation is off.
const IsolationHint = "Browser isolation opens each profile's console in its own browser profile (chrome, brave, edge), so accounts stay signed in side by side: hodor config set browser_isolation true"

// ForWriter returns the styles for w: colour rules of the file when w is an
// *os.File, plain text for any other writer.
func ForWriter(w io.Writer) Styles { return stylesForWriter(w) }

func stylesForWriter(w io.Writer) Styles {
	if f, ok := w.(*os.File); ok {
		return For(f)
	}
	r := lipgloss.NewRenderer(w)
	r.SetColorProfile(termenv.Ascii)
	return Styles{r: r}
}

// Warnf prints `! hodor: warning: <message>` to w, with the
// `! hodor: warning:` part in Torch amber. The literal text stays greppable
// when colour is off.
func Warnf(w io.Writer, format string, args ...any) {
	s := stylesForWriter(w)
	fmt.Fprintf(w, "%s %s\n", s.Warn("! hodor: warning:"), fmt.Sprintf(format, args...))
}

// Errorf prints `✗ hodor: <message>` to w: the ✗ in bold Weirwood, the
// prefix in bold DoorWood and the message plain.
func Errorf(w io.Writer, format string, args ...any) {
	s := stylesForWriter(w)
	fmt.Fprintf(w, "%s %s %s\n", s.Error("✗"), s.Prefix(), fmt.Sprintf(format, args...))
}

// Hint prints an indented, dim hint line to w.
func Hint(w io.Writer, text string) {
	fmt.Fprintf(w, "  %s\n", stylesForWriter(w).Dim(text))
}
