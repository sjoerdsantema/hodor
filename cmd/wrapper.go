package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/sjoerdsantema/hodor/internal/shellrc"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"golang.org/x/term"
)

// missingWrapper runs when the assume path is used without the shell
// function. If the startup file already loads it, the shell only needs a
// reload. Otherwise, in a terminal, it offers to add the line; without one
// (or for an unsupported shell) it prints the manual instructions.
func missingWrapper() {
	rc, err := shellrc.Detect()
	if err != nil {
		fmt.Fprintf(os.Stderr, `%s changing the environment of your shell needs the hodor shell function.
Add this line to ~/.zshrc (or ~/.bash_profile for bash, with "init bash") and open a new terminal:

  %s
`, ui.Prefix(), ui.Code(`eval "$(command hodor init zsh)"`))
		return
	}

	if f, ok := rc.Installed(); ok {
		fmt.Fprintf(os.Stderr, "%s %s loads the hodor shell function, but this shell started before it was added.\nOpen a new terminal, or run %s, then try again.\n",
			ui.Prefix(), shellrc.Display(f), ui.Code("exec "+rc.Shell))
		return
	}

	target := shellrc.Display(rc.Target)
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stderr.Fd())) {
		fmt.Fprintf(os.Stderr, "%s changing the environment of your shell needs the hodor shell function.\nAdd this line to %s and open a new terminal:\n\n  %s\n",
			ui.Prefix(), target, ui.Code(rc.Line()))
		return
	}

	fmt.Fprintf(os.Stderr, "%s changing the environment of your shell needs a small shell function.\nhodor can add this line to %s:\n\n  %s\n\nAdd it now? [Y/n] ",
		ui.Prefix(), target, ui.Code(rc.Line()))
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "", "y", "yes":
	default:
		fmt.Fprintf(os.Stderr, "Not changed. Add the line yourself when you're ready, or use %s, which works without it.\n",
			ui.Code("hodor exec <profile> -- <command>"))
		return
	}
	if err := rc.Install(); err != nil {
		ui.Errorf(os.Stderr, "could not update %s: %v", target, err)
		return
	}
	fmt.Fprintf(os.Stderr, "%s %s\nOpen a new terminal, or run %s, then run hodor again.\n",
		ui.Prefix(), ui.Success("added to "+target), ui.Code("exec "+rc.Shell))
}
