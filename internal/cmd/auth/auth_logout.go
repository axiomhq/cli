package auth

import (
	"context"
	"fmt"

	"github.com/AlecAivazis/survey/v2"
	"github.com/MakeNowJust/heredoc"
	"github.com/pelletier/go-toml"
	"github.com/spf13/cobra"

	"github.com/axiomhq/cli/internal/cmdutil"
	"github.com/axiomhq/cli/internal/config"
	"github.com/axiomhq/cli/pkg/surveyext"
)

type logoutOptions struct {
	*cmdutil.Factory

	// Alias of the deployment to delete. If not supplied as a flag, which is
	// optional, the user will be asked for it.
	Alias string
	// Force the deleteion and skip the confirmation prompt.
	Force bool
}

func newLogoutCmd(f *cmdutil.Factory) *cobra.Command {
	opts := &logoutOptions{
		Factory: f,
	}

	cmd := &cobra.Command{
		Use:   "logout [<alias>] [-f|--force]",
		Short: "Logout of Axiom",

		DisableFlagsInUseLine: true,

		Args:              cmdutil.PopulateFromArgs(f, &opts.Alias),
		ValidArgsFunction: deploymentCompletionFunc(f.Config),

		Example: heredoc.Doc(`
			# Select the deployment to log out of:
			$ axiom auth logout
			
			# Log out of a specified deployment:
			$ axiom auth logout axiom-eu-west-1
		`),

		PreRunE: cmdutil.ChainRunFuncs(
			cmdutil.AsksForSetup(f, NewLoginCmd(f)),
			cmdutil.NeedsDeployments(f),
			cmdutil.NeedsValidDeployment(f, &opts.Alias),
		),

		RunE: func(cmd *cobra.Command, _ []string) error {
			if opts.Alias == "" {
				options := opts.Config.DeploymentAliases()
				if err := survey.AskOne(&survey.Select{
					Message: "Which deployment to log out off?",
					Default: options[0],
					Options: options,
				}, &opts.Alias, opts.IO.SurveyIO()); err != nil {
					return err
				}
			}

			return runLogout(cmd.Context(), opts)
		},
	}

	cmd.Flags().BoolVarP(&opts.Force, "force", "f", false, "Skip the confirmation prompt")

	_ = cmd.RegisterFlagCompletionFunc("force", cmdutil.NoCompletion)

	if !opts.IO.IsInteractive() {
		_ = cmd.MarkFlagRequired("force")
	}

	return cmd
}

func runLogout(ctx context.Context, opts *logoutOptions) error {
	// Logging out must be forced if not running interactively.
	if !opts.IO.IsInteractive() && !opts.Force {
		return cmdutil.ErrSilent
	}

	if !opts.Force {
		msg := fmt.Sprintf("Are you sure you want to log out of deployment %q?", opts.Alias)
		if overwrite, err := surveyext.AskConfirm(msg, false, opts.IO.SurveyIO()); err != nil {
			return err
		} else if !overwrite {
			return cmdutil.ErrSilent
		}
	}

	if err := config.Update(ctx, opts.Config.ConfigFilePath, func(tree *toml.Tree) error {
		if tree.Get("active_deployment") == opts.Alias {
			tree.Set("active_deployment", "")
		}
		if !tree.HasPath([]string{deploymentsKey, opts.Alias}) {
			return nil
		}
		return tree.DeletePath([]string{deploymentsKey, opts.Alias})
	}); err != nil {
		return err
	}

	if opts.IO.IsStdoutTTY() {
		cs := opts.IO.ColorScheme()
		fmt.Fprintf(opts.IO.ErrOut(), "%s Logged out of deployment %s\n",
			cs.SuccessIcon(), cs.Bold(opts.Alias))
	}

	return nil
}
