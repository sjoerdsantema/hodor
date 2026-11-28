package doctor

import "fmt"

// Header is the first line of the human doctor output.
const Header = "hodor doctor · inspecting the door"

// Verdict summarises checks in one themed line without the leading symbol.
// The returned status is the worst status among the checks, which decides
// the symbol and colour of the line.
func Verdict(checks []Check) (Status, string) {
	var warns, fails int
	for _, c := range checks {
		switch c.Status {
		case Warn:
			warns++
		case Fail:
			fails++
		}
	}
	switch {
	case fails > 0:
		return Fail, fmt.Sprintf("The door is breached: %d failed, %d warning(s). Hold the door and fix the items above.", fails, warns)
	case warns > 0:
		return Warn, fmt.Sprintf("The door holds, but it creaks: %d warning(s).", warns)
	default:
		noun := "checks"
		if len(checks) == 1 {
			noun = "check"
		}
		return OK, fmt.Sprintf("The door holds. %d %s passed. Hodor!", len(checks), noun)
	}
}
