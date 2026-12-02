package config

import (
	"fmt"

	"github.com/MakeNowJust/heredoc"
	"github.com/pelletier/go-toml"
	"github.com/spf13/cobra"

	"github.com/axiomhq/cli/internal/cmdutil"
	"github.com/axiomhq/cli/internal/config"
)

func newSetCmd(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a configuration value",
		Long:  `Set a configuration value by specifying its key and value.`,

		DisableFlagsInUseLine: true,

		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: keyCompletionFunc(f.Config),

		Example: heredoc.Doc(`
			# Set the url for a configured deployment:
			$ axiom config set "deployments.axiom-eu-west-1" "https://axiom.eu-west-1.aws.com"

			# Set the url for a deployment configured in the given configuration
			# file:
			$ axiom config set "deployments.axiom-eu-west-1" "https://axiom.eu-west-1.aws.com" -C /etc/axiom/cli.toml
		`),

		RunE: func(cmd *cobra.Command, args []string) error {
			return config.Update(cmd.Context(), f.Config.ConfigFilePath, func(tree *toml.Tree) error {
				if !tree.Has(args[0]) {
					return fmt.Errorf("got no key %q", args[0])
				}
				tree.Set(args[0], args[1])
				var stored config.Config
				return tree.Unmarshal(&stored)
			})
		},
	}

	return cmd
}
