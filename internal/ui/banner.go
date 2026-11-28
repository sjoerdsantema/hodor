package ui

import "strings"

// doorArt is a plain ASCII door: two panels and a knob. Every line has the
// same width so the caption column lines up.
var doorArt = []string{
	" ____________ ",
	"|  ________  |",
	"| |   ||   | |",
	"| |   ||  o| |",
	"| |___||___| |",
	"|____________|",
}

// Banner returns the door banner (6 lines, about 30 columns, ending in a
// newline): the door in DoorWood with "HODOR" in bold and "hold the door"
// dim beside its knob. Plain text when colour is off for the stream.
func (s Styles) Banner() string {
	var b strings.Builder
	for i, line := range doorArt {
		b.WriteString(s.Code(line))
		switch i {
		case 2:
			b.WriteString("  " + s.Heading("HODOR"))
		case 3:
			b.WriteString("  " + s.Dim("· hold the door"))
		}
		b.WriteByte('\n')
	}
	return b.String()
}
