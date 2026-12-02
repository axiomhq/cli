package config

import (
	"context"
	"fmt"

	"github.com/pelletier/go-toml"
)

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
		data, err := toml.Marshal(deployment)
		if err != nil {
			return err
		}
		entry, err := toml.LoadBytes(data)
		if err != nil {
			return err
		}
		tree.SetPath([]string{"deployments", alias}, entry)

		return nil
	})
}
