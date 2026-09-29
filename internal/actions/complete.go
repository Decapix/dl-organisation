package actions

import (
	"fmt"

	"github.com/Decapix/dl-organisation/internal/cli"
)

// Complete prints one "number name" line per slot. It is plumbing for the
// shell tab completion installed by `dl init`: each shell script turns the
// lines into candidates, so typing `dl <TAB>` offers slots, not files.
func Complete(env *Env, cmd cli.Command) error {
	for _, sl := range env.Store.All() {
		fmt.Fprintf(env.Out, "%d %s\n", sl.Number, sl.DisplayName())
	}
	return nil
}
