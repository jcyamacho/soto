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
		RunE:  helpOrUnknown,
	}

	cmd.AddCommand(a.shellInitCommand())

	return cmd
}

func (a *app) shellInitCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "init <zsh|bash|fish>",
		Short: "Print the shell function and the completions",
		Long: "Prints shell code that defines a function named soto and completions.\n" +
			"The function changes directory when create or switch succeeds, and when\n" +
			"remove deletes the current directory.\n\n" +
			"Load it from the startup file of the shell:\n\n" +
			"  eval \"$(soto shell init zsh)\"     # zsh, after compinit\n" +
			"  eval \"$(soto shell init bash)\"    # bash\n" +
			"  soto shell init fish | source     # fish",
		Args:      checkArgs(cobra.ExactArgs(1)),
		ValidArgs: []string{"zsh", "bash", "fish"},
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.shellInit(cmd.Root(), args[0])
		},
	}
}

// shellInit prints the function for a shell and the completions of root.
func (a *app) shellInit(root *cobra.Command, shell string) error {
	var function string
	var completions func(io.Writer) error

	switch shell {
	case "zsh":
		function = posixFunction
		completions = root.GenZshCompletion
	case "bash":
		function = posixFunction
		completions = func(w io.Writer) error { return root.GenBashCompletionV2(w, true) }
	case "fish":
		function = fishFunction
		completions = func(w io.Writer) error { return root.GenFishCompletion(w, true) }
	default:
		return usageErrorf("unknown shell %q; soto supports zsh, bash, and fish", shell)
	}

	if _, err := fmt.Fprintln(a.env.Stdout, function); err != nil {
		return err
	}

	return completions(a.env.Stdout)
}
