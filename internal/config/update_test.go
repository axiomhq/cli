package config_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/axiomhq/cli/internal/config"
)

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
