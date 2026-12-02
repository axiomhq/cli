package auth

import (
	"fmt"

	"github.com/AlecAivazis/survey/v2"
	"github.com/MakeNowJust/heredoc"
	"github.com/pelletier/go-toml"
	"github.com/spf13/cobra"

	"github.com/axiomhq/cli/internal/cmdutil"
	"github.com/axiomhq/cli/internal/config"
)

func newSelectCmd(f *cmdutil.Factory) *cobra.Command {
	var activeDeployment string

	cmd := &cobra.Command{
		Use:   "select [<alias>]",
		Short: "Select an Axiom configuration",
		Long: heredoc.Doc(`
			Select an Axiom configuration to use by default and persist the choice
			in the configuration file.
		`),

		DisableFlagsInUseLine: true,

		Args:              cmdutil.PopulateFromArgs(f, &activeDeployment),
		ValidArgsFunction: deploymentCompletionFunc(f.Config),

		Example: heredoc.Doc(`
			# Select the deployment to use by default:
			$ axiom auth select
			
			# Specify the deployment to use by default:
			$ axiom auth select axiom-eu-west-1
		`),

		PreRunE: cmdutil.ChainRunFuncs(
			cmdutil.AsksForSetup(f, NewLoginCmd(f)),
			cmdutil.NeedsDeployments(f),
			cmdutil.NeedsValidDeployment(f, &activeDeployment),
		),

		RunE: func(cmd *cobra.Command, _ []string) error {
			if activeDeployment == "" {
				options := f.Config.DeploymentAliases()
				if err := survey.AskOne(&survey.Select{
					Message: "Which deployment to select?",
					Default: options[0],
					Options: options,
				}, &activeDeployment, f.IO.SurveyIO()); err != nil {
					return err
				}
			}

			if err := config.Update(cmd.Context(), f.Config.ConfigFilePath, func(tree *toml.Tree) error {
				if !tree.HasPath([]string{deploymentsKey, activeDeployment}) {
					return fmt.Errorf("deployment %q no longer exists", activeDeployment)
				}
				tree.Set("active_deployment", activeDeployment)
				return nil
			}); err != nil {
				return err
			}

			cs := f.IO.ColorScheme()
			fmt.Fprintf(f.IO.ErrOut(), "%s Now using deployment %s by default\n",
				cs.SuccessIcon(), cs.Bold(activeDeployment))

			return nil
		},
	}

	return cmd
}
