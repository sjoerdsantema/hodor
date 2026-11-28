package cmd

import (
	"os"
	"strings"

	"github.com/sjoerdsantema/hodor/internal/ui"
	"github.com/spf13/cobra"
)

// helpFile is the stream help and usage text is written to: stdout, or
// stderr under the shell wrapper (which evals stdout). Colour in help is
// decided from this stream.
func helpFile() *os.File {
	if os.Getenv(shellEnv) == "1" {
		return os.Stderr
	}
	return os.Stdout
}

func helpStyles() ui.Styles { return ui.For(helpFile()) }

// The template funcs return their input unchanged when colour is off, so
// plain help is byte-for-byte what cobra's default templates produce.
func init() {
	cobra.AddTemplateFunc("heading", func(s string) string { return helpStyles().Heading(s) })
	cobra.AddTemplateFunc("cmdname", func(name string, padding int) string {
		// Pad first, then style only the name, so escape codes never count
		// towards the column width.
		pad := ""
		if n := padding - len(name); n > 0 {
			pad = strings.Repeat(" ", n)
		}
		return helpStyles().Info(name) + pad
	})
	cobra.AddTemplateFunc("flagtext", styleFlagUsages)
	cobra.AddTemplateFunc("dim", func(s string) string { return helpStyles().Dim(s) })

	rootCmd.SetUsageTemplate(usageTemplate)
	rootCmd.SetHelpTemplate(helpTemplate)
}

// styleFlagUsages colours the flag column of pflag's FlagUsages output. A
// flag line is indentation, the flags ("-r, --region string", single spaces
// only), at least two spaces, then the description. Continuation lines of
// multi-line descriptions are left alone.
func styleFlagUsages(usages string) string {
	s := helpStyles()
	lines := strings.Split(usages, "\n")
	for i, line := range lines {
		body := strings.TrimLeft(line, " ")
		if !strings.HasPrefix(body, "-") {
			continue
		}
		indent := line[:len(line)-len(body)]
		flags, rest := body, ""
		if j := strings.Index(body, "  "); j >= 0 {
			flags, rest = body[:j], body[j:]
		}
		lines[i] = indent + s.Info(flags) + rest
	}
	return strings.Join(lines, "\n")
}

// usageTemplate is cobra's default usage template with styled headings,
// command names, flags and footer. The structure (and so the plain output)
// is unchanged: tooling extracts the command list with
// awk '/Available Commands:/{f=1;next} /^$/{f=0} f{print $1}'.
const usageTemplate = `{{heading "Usage:"}}{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [command]{{end}}{{if gt (len .Aliases) 0}}

{{heading "Aliases:"}}
  {{.NameAndAliases}}{{end}}{{if .HasExample}}

{{heading "Examples:"}}
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}{{$cmds := .Commands}}{{if eq (len .Groups) 0}}

{{heading "Available Commands:"}}{{range $cmds}}{{if (or .IsAvailableCommand (eq .Name "help"))}}
  {{cmdname .Name .NamePadding}} {{.Short}}{{end}}{{end}}{{else}}{{range $group := .Groups}}

{{heading .Title}}{{range $cmds}}{{if (and (eq .GroupID $group.ID) (or .IsAvailableCommand (eq .Name "help")))}}
  {{cmdname .Name .NamePadding}} {{.Short}}{{end}}{{end}}{{end}}{{if not .AllChildCommandsHaveGroup}}

{{heading "Additional Commands:"}}{{range $cmds}}{{if (and (eq .GroupID "") (or .IsAvailableCommand (eq .Name "help")))}}
  {{cmdname .Name .NamePadding}} {{.Short}}{{end}}{{end}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

{{heading "Flags:"}}
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces | flagtext}}{{end}}{{if .HasAvailableInheritedFlags}}

{{heading "Global Flags:"}}
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces | flagtext}}{{end}}{{if .HasHelpSubCommands}}

{{heading "Additional help topics:"}}{{range .Commands}}{{if .IsAdditionalHelpTopicCommand}}
  {{cmdname .CommandPath .CommandPathPadding}} {{.Short}}{{end}}{{end}}{{end}}{{if .HasAvailableSubCommands}}

{{dim (printf "Use \"%s [command] --help\" for more information about a command." .CommandPath)}}{{end}}
`

// helpTemplate is cobra's default help template.
const helpTemplate = `{{with (or .Long .Short)}}{{. | trimTrailingWhitespaces}}

{{end}}{{if or .Runnable .HasSubCommands}}{{.UsageString}}{{end}}`
