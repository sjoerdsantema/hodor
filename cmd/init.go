package cmd

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:   "init zsh|bash",
	Short: "Print the shell function that lets lieuwe change your shell's environment",
	Long: `Print a shell function named lieuwe. A program cannot change the
environment of the shell that started it, so the function runs the binary and
evals the export/unset statements it prints.

Add one of these lines to your shell startup file:

  ~/.zshrc:        eval "$(command lieuwe init zsh)"
  ~/.bash_profile: eval "$(command lieuwe init bash)"`,
	Args:      cobra.ExactArgs(1),
	ValidArgs: []string{"zsh", "bash"},
	RunE: func(cmd *cobra.Command, args []string) error {
		switch args[0] {
		case "zsh", "bash":
		default:
			return fmt.Errorf("unsupported shell %q (supported: zsh, bash)", args[0])
		}
		_, err := fmt.Fprint(os.Stdout, wrapperScript(args[0], passThroughWords()))
		return err
	},
}

func init() {
	rootCmd.AddCommand(initCmd)
}

// passThroughWords returns the first arguments for which the wrapper runs the
// binary directly instead of evaluating its output: every registered
// subcommand (and alias) plus the help and version flags.
func passThroughWords() []string {
	seen := map[string]bool{"help": true, "completion": true, "--help": true, "-h": true, "--version": true}
	for _, c := range rootCmd.Commands() {
		seen[c.Name()] = true
		for _, a := range c.Aliases {
			seen[a] = true
		}
	}
	words := make([]string, 0, len(seen))
	for w := range seen {
		words = append(words, w)
	}
	sort.Strings(words)
	return words
}

// wrapperScript renders the lieuwe shell function. The code is plain POSIX
// sh plus `local`, so it works in zsh and in macOS's bash 3.2.
func wrapperScript(shell string, words []string) string {
	return fmt.Sprintf(`# lieuwe shell integration (%[1]s). Load it with:
#   eval "$(command lieuwe init %[1]s)"
lieuwe() {
  case "${1-}" in
    %[2]s)
      command lieuwe __expiry-check
      command lieuwe "$@"
      return $?
      ;;
  esac
  local __lieuwe_out
  __lieuwe_out="$(LIEUWE_SHELL=1 command lieuwe "$@")" || return $?
  eval "$__lieuwe_out"
  command lieuwe __expiry-check
}
`, shell, strings.Join(words, "|"))
}
