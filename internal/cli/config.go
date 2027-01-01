package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/config"
)

func (a *app) configCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "config",
		Short: "Edit the configuration",
		Long: "Opens the config directory in the editor named by $VISUAL or $EDITOR. The\n" +
			"editor must be able to open a directory. If the directory does not exist,\n" +
			"soto first creates it.",
		Args: checkArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error { return a.editConfig(cmd.Context()) },
	}
}

func (a *app) editConfig(ctx context.Context) error {
	dir, err := config.CreateDir(a.env.getenv, a.env.Home)
	if err != nil {
		return err
	}

	return a.edit(ctx, dir)
}
