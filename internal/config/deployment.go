package config

import (
	"context"
	"fmt"
	"strings"

	"github.com/pelletier/go-toml"
)

const deploymentsKey = "deployments"

// AddDeployment saves a new deployment without changing existing entries.
func AddDeployment(ctx context.Context, filename, alias string, deployment Deployment) error {
	return Update(ctx, filename, func(tree *toml.Tree) error {
		var stored Config
		if err := tree.Unmarshal(&stored); err != nil {
			return err
		}
		if _, exists := stored.Deployments[alias]; exists {
			return fmt.Errorf("deployment %q already exists", alias)
		}

		// NOTE: loading a single deployment makes it active even when no default is stored.
		// Preserve that choice when adding a second deployment.
		if stored.ActiveDeployment == "" && len(stored.Deployments) == 1 {
			for existing := range stored.Deployments {
				tree.Set("active_deployment", existing)
			}
		}
		if stored.ActiveDeployment == "" && len(stored.Deployments) == 0 {
			tree.Set("active_deployment", alias)
		}
		return setDeployment(tree, alias, deployment)
	})
}

// SaveAndSelectDeployment saves a login and makes it the default deployment.
func SaveAndSelectDeployment(ctx context.Context, filename, alias string, deployment Deployment, overwrite bool) error {
	return Update(ctx, filename, func(tree *toml.Tree) error {
		if tree.HasPath([]string{deploymentsKey, alias}) && !overwrite {
			return fmt.Errorf("deployment %q already exists; retry with --force to overwrite it", alias)
		}
		if err := setDeployment(tree, alias, deployment); err != nil {
			return err
		}
		tree.Set("active_deployment", alias)
		return nil
	})
}

// SelectDeployment changes the default to an existing deployment.
func SelectDeployment(ctx context.Context, filename, alias string) error {
	return Update(ctx, filename, func(tree *toml.Tree) error {
		if !tree.HasPath([]string{deploymentsKey, alias}) {
			return fmt.Errorf("deployment %q no longer exists", alias)
		}
		tree.Set("active_deployment", alias)
		return nil
	})
}

// RemoveDeployment deletes a deployment and clears its default selection.
func RemoveDeployment(ctx context.Context, filename, alias string) error {
	return Update(ctx, filename, func(tree *toml.Tree) error {
		if tree.Get("active_deployment") == alias {
			tree.Set("active_deployment", "")
		}
		if !tree.HasPath([]string{deploymentsKey, alias}) {
			return nil
		}
		return tree.DeletePath([]string{deploymentsKey, alias})
	})
}

// SetDeploymentToken saves a token only if its validated destination and organization still match.
func SetDeploymentToken(ctx context.Context, filename, alias string, validated Deployment, token string) error {
	return updateDeployment(ctx, filename, alias, func(tree *toml.Tree, current Deployment) error {
		// NOTE: token validation only applies to the destination and organization used for that request.
		if current.URL != validated.URL || current.OrganizationID != validated.OrganizationID {
			return fmt.Errorf("deployment %q no longer matches the validated configuration; retry with its saved configuration", alias)
		}
		tree.SetPath([]string{deploymentsKey, alias, "token"}, token)
		return nil
	})
}

// SetDeploymentOrganization saves an organization only if its validated destination and token still match.
func SetDeploymentOrganization(ctx context.Context, filename, alias string, validated Deployment, orgID string) error {
	return updateDeployment(ctx, filename, alias, func(tree *toml.Tree, current Deployment) error {
		// NOTE: organization access was checked with this destination and credential.
		if current.URL != validated.URL || current.Token != validated.Token {
			return fmt.Errorf("deployment %q no longer matches the validated configuration; retry with its saved configuration", alias)
		}
		tree.SetPath([]string{deploymentsKey, alias, "org_id"}, orgID)
		return nil
	})
}

func updateDeployment(ctx context.Context, filename, alias string, change func(*toml.Tree, Deployment) error) error {
	return Update(ctx, filename, func(tree *toml.Tree) error {
		if !tree.HasPath([]string{deploymentsKey, alias}) {
			return fmt.Errorf("deployment %q no longer exists", alias)
		}
		var stored Config
		if err := tree.Unmarshal(&stored); err != nil {
			return err
		}
		current := stored.Deployments[alias]
		current.URL = strings.ReplaceAll(current.URL, "cloud.", "api.")
		return change(tree, current)
	})
}

func setDeployment(tree *toml.Tree, alias string, deployment Deployment) error {
	data, err := toml.Marshal(deployment)
	if err != nil {
		return err
	}
	entry, err := toml.LoadBytes(data)
	if err != nil {
		return err
	}
	tree.SetPath([]string{deploymentsKey, alias}, entry)
	return nil
}
