package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/pelletier/go-toml"
	"github.com/stretchr/testify/require"

	"github.com/axiomhq/cli/internal/cmdutil"
	"github.com/axiomhq/cli/internal/config"
	"github.com/axiomhq/cli/pkg/terminal"
)

func TestLoginPreservesConcurrentDeployment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"user","name":"Test"}`))
	}))
	defer server.Close()
	filename := filepath.Join(t.TempDir(), "config.toml")
	stale := &config.Config{ConfigFilePath: filename, Deployments: map[string]config.Deployment{}}
	require.NoError(t, config.AddDeployment(context.Background(), filename, "new-org", config.Deployment{Token: "xaat-new"}))
	input, err := os.CreateTemp(t.TempDir(), "stdin")
	require.NoError(t, err)
	defer input.Close()
	_, err = input.WriteString("xapt-login\n")
	require.NoError(t, err)
	_, err = input.Seek(0, 0)
	require.NoError(t, err)
	previousStdin := os.Stdin
	os.Stdin = input
	defer func() { os.Stdin = previousStdin }()
	opts := &loginOptions{
		Factory: &cmdutil.Factory{Config: stale, IO: terminal.NewIO()},
		Alias:   "existing", OrganizationID: "existing-org", apiURL: server.URL,
	}
	require.NoError(t, runLogin(context.Background(), opts))
	tree, err := toml.LoadFile(filename)
	require.NoError(t, err)
	require.Equal(t, "xaat-new", tree.Get("deployments.new-org.token"))
	require.Equal(t, "xapt-login", tree.Get("deployments.existing.token"))
	require.Equal(t, "existing", tree.Get("active_deployment"))
}
