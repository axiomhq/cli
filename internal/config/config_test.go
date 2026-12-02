package config_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pelletier/go-toml"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/axiomhq/cli/internal/config"
)

var configFile = `
active_deployment = "axiom-eu-west-1"

[deployments]

[deployments.app]
url = "axiom-app.aws.com"
token = "this-is-obviously-stupid"
org_id = "axiomers-dh71"

[deployments.axiom-eu-west-1]
url = "axiom-eu-west-1.aws.com"
token = "this-is-obviously-stupid"
org_id = ""

[deployments.axiom-eu-west-2]
url = "axiom-eu-west-2.aws.com"
token = "this-is-obviously-more-stupid"
org_id = ""
`

type TestConfigSuite struct {
	suite.Suite
}

func TestFileSystem(t *testing.T) {
	suite.Run(t, new(TestConfigSuite))
}

func (s *TestConfigSuite) SetupTest() {
	s.Require().NoError(os.Unsetenv("AXIOM_DEPLOYMENT"))
}

// Make sure TOML configuration is properly loaded and the active deployment is
// overwritten from the environment.
func (s *TestConfigSuite) TestLoad() {
	s.Require().NoError(os.Setenv("AXIOM_DEPLOYMENT", "axiom-eu-west-2"))

	cfg, err := config.LoadFromReader(strings.NewReader(configFile))
	s.Require().NoError(err)
	s.Require().NotEmpty(cfg)

	s.Equal("axiom-eu-west-2", cfg.ActiveDeployment)
	s.Len(cfg.Deployments, 3)
}

// TestUpdateFileMode pins the file mode of the on-disk configuration file at
// 0o600 so the embedded per-deployment tokens are not exposed to other local
// users. Covers both a freshly created file and a pre-existing wider-mode file
// left behind by older CLI versions.
func TestUpdateFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix file mode semantics do not apply on Windows")
	}

	writeConfig := func(path string) error {
		return config.Update(context.Background(), path, func(tree *toml.Tree) error {
			tree.Set("active_deployment", "test")
			tree.SetPath([]string{"deployments", "test", "token"}, "xaat-secret")
			return nil
		})
	}

	t.Run("new file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), ".axiom.toml")
		if err := writeConfig(path); err != nil {
			t.Fatalf("Update: %v", err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat: %v", err)
		}
		if got, want := info.Mode().Perm(), os.FileMode(0o600); got != want {
			t.Errorf("mode = %o, want %o", got, want)
		}
	})

	t.Run("existing wider file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), ".axiom.toml")
		if err := os.WriteFile(path, []byte("active_deployment = \"\"\n"), 0o600); err != nil {
			t.Fatalf("seed: %v", err)
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatalf("seed chmod: %v", err)
		}
		if err := writeConfig(path); err != nil {
			t.Fatalf("Update: %v", err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat: %v", err)
		}
		if got, want := info.Mode().Perm(), os.FileMode(0o600); got != want {
			t.Errorf("mode = %o, want %o", got, want)
		}
	})
}

func TestReplaceRejectsConcurrentChanges(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "config.toml")
	original := []byte("active_deployment = ''\n")
	edited := []byte("# user's edit\nactive_deployment = ''\n")
	require.NoError(t, os.WriteFile(filename, original, 0o600))
	require.NoError(t, config.Replace(context.Background(), filename, original, edited))
	saved, err := os.ReadFile(filename)
	require.NoError(t, err)
	require.Equal(t, edited, saved)

	require.NoError(t, config.AddDeployment(context.Background(), filename, "new-org", config.Deployment{Token: "xaat-new"}))
	current, err := os.ReadFile(filename)
	require.NoError(t, err)
	require.ErrorContains(t, config.Replace(context.Background(), filename, edited, original), "configuration changed while editing")
	saved, err = os.ReadFile(filename)
	require.NoError(t, err)
	require.Equal(t, current, saved)
}
