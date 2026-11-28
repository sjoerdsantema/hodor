package cmd

import (
	"fmt"
	"math/rand/v2"
	"os"
	"time"

	"github.com/sjoerdsantema/hodor/internal/ui"
	"github.com/spf13/cobra"
)

var holdTheDoorQuote bool

// holdTheDoorCmd is a hidden easter egg that explains the name. It reads no
// config and makes no network calls; everything goes to stderr.
var holdTheDoorCmd = &cobra.Command{
	Use:    "hold-the-door",
	Short:  "Tell the story behind the name",
	Hidden: true,
	Args:   cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		w := os.Stderr
		s := ui.Stderr()
		if holdTheDoorQuote {
			now := uint64(time.Now().UnixNano())
			r := rand.New(rand.NewPCG(now, now>>32))
			fmt.Fprintln(w, s.Info(ui.DoorQuotes[r.IntN(len(ui.DoorQuotes))]))
			return nil
		}
		fmt.Fprint(w, s.Banner())
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Hodor holds the door between your shell and AWS: one `hodor <profile>`")
		fmt.Fprintln(w, "and the White Walkers (expired tokens) stay outside.")
		fmt.Fprintln(w, s.Dim("Behind him, every account is a room and every role a key; the SSO token is"))
		fmt.Fprintln(w, s.Dim("the raven that says you may enter. When winter comes, `hodor login` again."))
		fmt.Fprintln(w)
		fmt.Fprintln(w, s.Title("Hold the door! Hold the door! Hold the door! Hodor!"))
		return nil
	},
}

func init() {
	holdTheDoorCmd.Flags().BoolVar(&holdTheDoorQuote, "quote", false, "print one random themed one-liner")
	rootCmd.AddCommand(holdTheDoorCmd)
}
