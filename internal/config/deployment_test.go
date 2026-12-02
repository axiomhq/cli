package config_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/pelletier/go-toml"
	"github.com/stretchr/testify/require"

	"github.com/axiomhq/cli/internal/config"
)

func TestAddDeploymentPreservesConcurrentSaves(t *testing.T) {
	for _, tc := range []struct{ name, prefix, extra, active string }{
		{name: "implicit default", active: "existing"},
		{name: "explicit default", prefix: "active_deployment = 'other'\n", extra: "[deployments.other]\ntoken = 'xapt-other'\n", active: "other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "config.toml")
			const existing = "future_setting = true\n[deployments.existing]\nurl = 'https://api.axiom.co'\ntoken = 'xapt-existing'\norg_id = 'existing-org'\nfuture_field = 'preserve-me'\n"
			require.NoError(t, os.WriteFile(filename, []byte(tc.prefix+existing+tc.extra), 0o600))
			t.Setenv("AXIOM_DEPLOYMENT", "ignore-env-default")
			t.Setenv("AXIOM_TOKEN", "ignore-env-token")
			const count = 8
			want := make(map[string]config.Deployment, count)
			start := make(chan struct{})
			errs := make(chan error, count)
			var wg sync.WaitGroup
			for i := range count {
				alias := fmt.Sprintf("new.org-%d", i)
				dep := config.Deployment{URL: "https://api.axiom.co", Token: "xaat-" + alias, OrganizationID: alias, ClaimURL: "https://app.axiom.co/claim", ExpiresAt: "2027-01-02T12:00:00Z"}
				want[alias] = dep
				wg.Go(func() {
					<-start
					errs <- config.AddDeployment(context.Background(), filename, alias, dep)
				})
			}
			close(start)
			wg.Wait()
			close(errs)
			for err := range errs {
				require.NoError(t, err)
			}
			tree, err := toml.LoadFile(filename)
			require.NoError(t, err)
			require.Equal(t, tc.active, tree.Get("active_deployment"))
			require.Equal(t, true, tree.Get("future_setting"))
			require.Equal(t, "preserve-me", tree.Get("deployments.existing.future_field"))
			var cfg config.Config
			require.NoError(t, tree.Unmarshal(&cfg))
			require.Equal(t, "xapt-existing", cfg.Deployments["existing"].Token)
			delete(cfg.Deployments, "existing")
			if tc.extra != "" {
				require.Equal(t, "xapt-other", cfg.Deployments["other"].Token)
				delete(cfg.Deployments, "other")
			}
			require.Equal(t, want, cfg.Deployments)
		})
	}
}

func TestAddDeploymentThroughSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks requires extra privileges on Windows")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "target.toml")
	link := filepath.Join(dir, "config.toml")
	require.NoError(t, os.WriteFile(target, nil, 0o600))
	require.NoError(t, os.Symlink(target, link))
	require.NoError(t, config.AddDeployment(context.Background(), link, "test-org", config.Deployment{Token: "xaat-new"}))
	actual, err := os.Readlink(link)
	require.NoError(t, err)
	require.Equal(t, target, actual)
	tree, err := toml.LoadFile(target)
	require.NoError(t, err)
	require.Equal(t, "xaat-new", tree.Get("deployments.test-org.token"))
}
