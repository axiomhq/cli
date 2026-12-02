package auth

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/AlecAivazis/survey/v2"
	"github.com/MakeNowJust/heredoc"
	"github.com/axiomhq/axiom-go/axiom"
	"github.com/pelletier/go-toml"
	"github.com/pkg/browser"
	"github.com/spf13/cobra"

	"github.com/axiomhq/cli/internal/client"
	"github.com/axiomhq/cli/internal/client/auth"
	"github.com/axiomhq/cli/internal/cmdutil"
	"github.com/axiomhq/cli/internal/config"
	"github.com/axiomhq/cli/pkg/surveyext"
)

const (
	oAuth2ClientID = "13c885a8-f46a-4424-82d2-883cf7ccfe49"

	selectOrganizationMsg = "Which organization to use?"
)

type loginOptions struct {
	*cmdutil.Factory

	// AutoLogin specifies if the CLI redirects to the Axiom UI for
	// authentication.
	AutoLogin bool
	// Alias of the deployment for future reference. If not supplied as a flag,
	// which is optional, the user will be asked for it.
	Alias string
	// Token of the user who wants to authenticate against the deployment. The
	// user will be asked for it when running interactively. Otherwise, the
	// token is read from stdin.
	Token string
	// OrganizationID of the organization the supplied token is valid for. If
	// not supplied as a flag, which is optional, the user will be asked for it.
	OrganizationID string
	// Force the creation and skip the confirmation prompt.
	Force bool

	// Alternate deployment support:

	// Base URL of the deployment to authenticate with. Defaults to the Axiom
	// URL. Can be overwritten by a hidden flag.
	URL string

	// Parsed from the URL.
	appURL   string
	apiURL   string
	loginURL string
}

// NewLoginCmd creates ans returns the login command.
func NewLoginCmd(f *cmdutil.Factory) *cobra.Command {
	opts := &loginOptions{
		Factory: f,
	}

	cmd := &cobra.Command{
		Use:   "login [(-a|--alias) <alias>] [(-o|--org-id) <organization-id>] [-f|--force]",
		Short: "Login to Axiom",

		DisableFlagsInUseLine: true,

		Example: heredoc.Doc(`
			# Interactively authenticate against Axiom:
			$ axiom auth login
			
			# Provide parameters on the command-line:
			$ echo $AXIOM_TOKEN | axiom auth login --alias="axiom-mycompany" --org-id="fancy-horse-1234" -f
		`),

		PreRunE: func(cmd *cobra.Command, _ []string) (err error) {
			// Get specific URLs.
			if opts.appURL, err = client.GetAppURL(opts.URL); err != nil {
				return err
			} else if opts.apiURL, err = client.GetAPIURL(opts.URL); err != nil {
				return err
			} else if opts.loginURL, err = client.GetLoginURL(opts.URL); err != nil {
				return err
			}

			if opts.IO.IsStdinTTY() && !opts.IO.IsInteractive() {
				return errTokenNotPiped
			}
			if !opts.IO.IsInteractive() || opts.AutoLogin {
				return nil
			}
			return completeLogin(cmd.Context(), opts)
		},

		RunE: func(cmd *cobra.Command, _ []string) error {
			if opts.IO.IsInteractive() && opts.AutoLogin {
				return autoLogin(cmd.Context(), opts)
			}
			return runLogin(cmd.Context(), opts)
		},
	}

	cmd.Flags().BoolVar(&opts.AutoLogin, "auto-login", true, "Login through the Axiom UI")
	cmd.Flags().StringVarP(&opts.Alias, "alias", "a", "", "Alias of the deployment")
	cmd.Flags().StringVarP(&opts.OrganizationID, "org-id", "o", "", "Organization ID")
	cmd.Flags().BoolVarP(&opts.Force, "force", "f", false, "Skip the confirmation prompt")
	cmd.Flags().StringVarP(&opts.URL, "url", "u", client.BaseURL, "Url of the deployment")

	_ = cmd.RegisterFlagCompletionFunc("auto-login", cmdutil.NoCompletion)
	_ = cmd.RegisterFlagCompletionFunc("alias", cmdutil.NoCompletion)
	_ = cmd.RegisterFlagCompletionFunc("org-id", cmdutil.NoCompletion)
	_ = cmd.RegisterFlagCompletionFunc("force", cmdutil.NoCompletion)
	_ = cmd.RegisterFlagCompletionFunc("url", cmdutil.NoCompletion)

	if !opts.IO.IsInteractive() {
		_ = cmd.MarkFlagRequired("alias")
		_ = cmd.MarkFlagRequired("org-id")
	}

	_ = cmd.Flags().MarkHidden("url")

	return cmd
}

func completeLogin(ctx context.Context, opts *loginOptions) error {
	// Suggest this URL to the user for creating a personal token.
	u, err := url.ParseRequestURI(opts.appURL)
	if err != nil {
		return err
	}
	u.Path = "/profile"

	// 1. Wheather to open the browser or not.
	askTokenMsg := "What is your personal access token?"
	if ok, err := surveyext.AskConfirm("You need to retrieve a personal access token from your profile page. Should I open that page in your default browser?",
		true, opts.IO.SurveyIO()); err != nil {
		return err
	} else if !ok {
		askTokenMsg = fmt.Sprintf("What is your personal access token (create one over at %s)?", u.String())
	} else if err = browser.OpenURL(u.String()); err != nil {
		return err
	}

	// 2. The token to use.
	if err := survey.AskOne(&survey.Password{
		Message: askTokenMsg,
	}, &opts.Token, survey.WithValidator(survey.ComposeValidators(
		survey.Required,
		surveyext.ValidateToken,
	)), opts.IO.SurveyIO()); err != nil {
		return err
	}

	// 3. Try to authenticate and fetch the organizations available to the user.
	// If only one organization is available, that one is selected by default,
	// without asking the user for it.
	if opts.OrganizationID == "" {
		axiomClient, err := client.New(ctx, opts.apiURL, opts.Token, "axiom", "", "", opts.Config.Insecure)
		if err != nil {
			return err
		} else if err = axiomClient.Options(axiom.SetOrganizationID("")); err != nil {
			return err
		}

		if organizations, err := axiomClient.Organizations.List(ctx); err != nil {
			return err
		} else if len(organizations) == 1 {
			opts.OrganizationID = organizations[0].ID
		} else {
			sort.Slice(organizations, func(i, j int) bool {
				return strings.ToLower(organizations[i].Name) < strings.ToLower(organizations[j].Name)
			})

			organizationNames := make([]string, len(organizations))
			for i, organization := range organizations {
				organizationNames[i] = organization.Name
			}

			var organizationName string
			if err := survey.AskOne(&survey.Select{
				Message: selectOrganizationMsg,
				Options: organizationNames,
				Default: organizationNames[0],
				Description: func(_ string, idx int) string {
					return organizations[idx].ID
				},
			}, &organizationName, opts.IO.SurveyIO()); err != nil {
				return err
			}

			for i, organization := range organizations {
				if organization.Name == organizationName {
					opts.OrganizationID = organizations[i].ID
					break
				}
			}
		}
	}

	// Make a useful suggestion for the alias to use (subdomain) but omit the
	// sugesstion if a deployment with that alias is already configured. Cut the
	// port, if present.
	hostRef := firstSubDomain(opts.URL)
	if _, ok := opts.Config.Deployments[hostRef]; ok {
		hostRef = ""
	}

	// Just use "axiom" as the alias if this is their first deployment and they
	// are authenticating against Axiom App.
	if hostRef == "axiom" {
		opts.Alias = hostRef
	}

	// 4. Ask for an alias to use.
	if opts.Alias == "" {
		if err := survey.AskOne(&survey.Input{
			Message: "Under which name should the deployment be referenced in the future?",
			Default: hostRef,
		}, &opts.Alias, survey.WithValidator(survey.ComposeValidators(
			survey.Required,
			survey.MinLength(3),
			surveyext.NotIn(opts.Config.DeploymentAliases()),
		)), opts.IO.SurveyIO()); err != nil {
			return err
		}
	}

	return nil
}

func autoLogin(ctx context.Context, opts *loginOptions) error {
	// 1. Wheather to open the browser or not. But the URL to open and have the
	// user login is presented nonetheless.
	stop := func() {}
	loginFunc := func(_ context.Context, loginURL string) error {
		if ok, err := surveyext.AskConfirm("You need to login to Axiom. Should I open your default browser?",
			true, opts.IO.SurveyIO()); err != nil {
			return err
		} else if !ok {
			fmt.Fprintf(opts.IO.ErrOut(), "Please open %s in your browser, manually.\n", loginURL)
		} else if err = browser.OpenURL(loginURL); err != nil {
			return err
		}

		fmt.Fprintln(opts.IO.ErrOut(), "Waiting for authentication...")

		stop = opts.IO.StartActivityIndicator()

		return nil
	}
	defer stop()

	// Wait five minutes before timing out.
	authContext, authCancel := context.WithTimeout(ctx, time.Minute*5)
	defer authCancel()

	var err error
	if opts.Token, err = auth.Login(authContext, oAuth2ClientID, opts.loginURL, loginFunc); err != nil {
		return err
	}

	// 2. Try to authenticate and fetch the organizations available to the user.
	// If only one organization is available, that one is selected by default,
	// without asking the user for it.
	if opts.OrganizationID == "" {
		axiomClient, err := client.New(ctx, opts.apiURL, opts.Token, "axiom", "", "", opts.Config.Insecure)
		if err != nil {
			return err
		} else if err = axiomClient.Options(axiom.SetOrganizationID("")); err != nil {
			return err
		}

		if organizations, err := axiomClient.Organizations.List(ctx); err != nil {
			return err
		} else if len(organizations) == 1 {
			opts.OrganizationID = organizations[0].ID
		} else {
			sort.Slice(organizations, func(i, j int) bool {
				return strings.ToLower(organizations[i].Name) < strings.ToLower(organizations[j].Name)
			})

			organizationNames := make([]string, len(organizations))
			for i, organization := range organizations {
				organizationNames[i] = organization.Name
			}

			stop()

			var organizationName string
			if err := survey.AskOne(&survey.Select{
				Message: selectOrganizationMsg,
				Options: organizationNames,
				Default: organizationNames[0],
				Description: func(_ string, idx int) string {
					return organizations[idx].ID
				},
			}, &organizationName, opts.IO.SurveyIO()); err != nil {
				return err
			}

			for i, organization := range organizations {
				if organization.Name == organizationName {
					opts.OrganizationID = organizations[i].ID
					break
				}
			}
		}
	}

	stop()

	// Make a useful suggestion for the alias to use (subdomain) but omit the
	// sugesstion if a deployment with that alias is already configured. Cut the
	// port, if present.
	hostRef := firstSubDomain(opts.URL)
	if _, ok := opts.Config.Deployments[hostRef]; ok {
		hostRef = ""
	}

	// Just use "axiom" as the alias if this is their first deployment and they
	// are authenticating against Axiom App.
	if hostRef == "axiom" {
		opts.Alias = hostRef
	}

	// 3. Ask for an alias to use.
	if opts.Alias == "" {
		if err := survey.AskOne(&survey.Input{
			Message: "Under which name should the deployment be referenced in the future?",
			Default: hostRef,
		}, &opts.Alias, survey.WithValidator(survey.ComposeValidators(
			survey.Required,
			survey.MinLength(3),
			surveyext.NotIn(opts.Config.DeploymentAliases()),
		)), opts.IO.SurveyIO()); err != nil {
			return err
		}
	}

	// 5. Try to login with the retrieved credentials.
	return runLogin(ctx, opts)
}

func runLogin(ctx context.Context, opts *loginOptions) error {
	// Read token from stdin, if no TTY is attached.
	if !opts.IO.IsStdinTTY() {
		var err error
		if opts.Token, err = readTokenFromStdIn(opts.IO.In()); err != nil {
			return err
		}
	}

	// If a deployment with the alias exists in the config, we ask the user if
	// he wants to overwrite it, if "--force" is not set. When not running
	// interactively, we abort and return, not overwriting anything.
	overwriteAllowed := opts.Force
	if _, ok := opts.Config.Deployments[opts.Alias]; ok && !opts.Force {
		if !opts.IO.IsInteractive() {
			return fmt.Errorf("deployment with alias %q already configured, overwrite with '-f|--force' flag", opts.Alias)
		}

		msg := fmt.Sprintf("Deployment with alias %q already configured! Overwrite?", opts.Alias)
		if overwrite, err := surveyext.AskConfirm(msg, false, opts.IO.SurveyIO()); err != nil {
			return err
		} else if !overwrite {
			return cmdutil.ErrSilent
		}
		overwriteAllowed = true
	}

	axiomClient, err := client.New(ctx, opts.apiURL, opts.Token, opts.OrganizationID, "", "", opts.Config.Insecure)
	if err != nil {
		return err
	}

	stop := opts.IO.StartActivityIndicator()
	defer stop()

	user, err := axiomClient.Users.Current(ctx)
	if err != nil {
		return err
	}

	stop()

	if opts.IO.IsStderrTTY() {
		cs := opts.IO.ColorScheme()

		if client.IsPersonalToken(opts.Token) {
			organization, err := axiomClient.Organizations.Get(ctx, opts.OrganizationID)
			if err != nil {
				return err
			}

			fmt.Fprintf(opts.IO.ErrOut(), "%s Logged in to organization %s as %s\n",
				cs.SuccessIcon(), cs.Bold(organization.Name), cs.Bold(user.Name))
		} else {
			fmt.Fprintf(opts.IO.ErrOut(), "%s Logged in to organization %s %s\n",
				cs.SuccessIcon(), cs.Bold(opts.OrganizationID), cs.Red(cs.Bold("(ingestion/query only!)")))
		}
	}

	if err := config.Update(ctx, opts.Config.ConfigFilePath, func(tree *toml.Tree) error {
		if tree.HasPath([]string{deploymentsKey, opts.Alias}) && !overwriteAllowed {
			return fmt.Errorf("deployment %q already exists; retry with --force to overwrite it", opts.Alias)
		}
		data, err := toml.Marshal(config.Deployment{
			URL: opts.apiURL, Token: opts.Token, OrganizationID: opts.OrganizationID,
		})
		if err != nil {
			return err
		}
		entry, err := toml.LoadBytes(data)
		if err != nil {
			return err
		}
		tree.SetPath([]string{deploymentsKey, opts.Alias}, entry)
		tree.Set("active_deployment", opts.Alias)
		return nil
	}); err != nil {
		return err
	}
	opts.Config.ActiveDeployment = opts.Alias
	opts.Config.Deployments[opts.Alias] = config.Deployment{
		URL: opts.apiURL, Token: opts.Token, OrganizationID: opts.OrganizationID,
	}
	return nil
}

func firstSubDomain(s string) string {
	u, err := url.ParseRequestURI(s)
	if err != nil {
		return ""
	}

	var hostRef string
	hostRefParts := strings.Split(u.Hostname(), ".")
	if len(hostRefParts) > 0 {
		hostRef = hostRefParts[0]
	}

	return strings.TrimLeft(hostRef, u.Scheme)
}
