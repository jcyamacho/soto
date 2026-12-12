package cli

import (
	_ "embed"
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// The functions run the program and then change directory, which a program
// cannot do for the shell that started it. soto prints each one with a blank
// line after it, before the completion script.
var (
	//go:embed shell/function.sh
	posixFunction string
	//go:embed shell/function.fish
	fishFunction string
)

func (a *app) shellCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "shell",
		Short: "Integrate soto with a shell",
		Args:  cobra.ArbitraryArgs,
		RunE:  a.run(helpOrUnknown),
	}

	cmd.AddCommand(a.shellInitCommand())

	return cmd
}

func (a *app) shellInitCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "init <zsh|bash|fish>",
		Short: "Print the shell function and the completions",
		Long: "Prints shell code that defines a function named soto and completions.\n" +
			"The function changes directory when create or switch succeeds.\n\n" +
			"Load it from the startup file of the shell:\n\n" +
			"  eval \"$(soto shell init zsh)\"     # zsh, after compinit\n" +
			"  eval \"$(soto shell init bash)\"    # bash\n" +
			"  soto shell init fish | source     # fish",
		Args:      cobra.ExactArgs(1),
		ValidArgs: []string{"zsh", "bash", "fish"},
		RunE: a.run(func(cmd *cobra.Command, args []string) error {
			out := a.env.Stdout
			root := cmd.Root()

			var function string
			var completions func(io.Writer) error

			switch args[0] {
			case "zsh":
				function, completions = posixFunction, root.GenZshCompletion
			case "bash":
				function = posixFunction
				completions = func(w io.Writer) error { return root.GenBashCompletionV2(w, true) }
			case "fish":
				function = fishFunction
				completions = func(w io.Writer) error { return root.GenFishCompletion(w, true) }
			default:
				return usageErrorf("unknown shell %q; soto supports zsh, bash, and fish", args[0])
			}

			if _, err := fmt.Fprintln(out, function); err != nil {
				return err
			}

			return completions(out)
		}),
	}
}
