package org_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/pelletier/go-toml"
	"github.com/stretchr/testify/require"

	"github.com/axiomhq/cli/internal/cmd/root"
	"github.com/axiomhq/cli/internal/cmdutil"
	"github.com/axiomhq/cli/internal/config"
	"github.com/axiomhq/cli/internal/testutil"
	"github.com/axiomhq/cli/pkg/terminal"
)

func TestConfigWritersPreserveOrganizationCreatedAfterConfigLoad(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		args                       []string
		key, value                 string
		changedField, changedValue string
	}{
		{"select", []string{"auth", "select", "second"}, "active_deployment", "second", "", ""},
		{"set", []string{"config", "set", "deployments.first.org_id", "changed-org"}, "deployments.first.org_id", "changed-org", "", ""},
		{"logout", []string{"auth", "logout", "second", "--force"}, "active_deployment", "first", "", ""},
		{"switch org", []string{"auth", "switch-org", "changed-org"}, "deployments.first.org_id", "changed-org", "", ""},
		{"update token", []string{"auth", "update-token"}, "deployments.first.token", "xapt-replacement", "", ""},
		{"token after URL change", []string{"auth", "update-token"}, "deployments.first.token", "xapt-first", "url", "https://other.example.invalid"},
		{"token after organization change", []string{"auth", "update-token"}, "deployments.first.token", "xapt-first", "org_id", "other-org"},
		{"organization after URL change", []string{"auth", "switch-org", "changed-org"}, "deployments.first.org_id", "first-org", "url", "https://other.example.invalid"},
		{"organization after token change", []string{"auth", "switch-org", "changed-org"}, "deployments.first.org_id", "first-org", "token", "xapt-other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "config.toml")
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/v2/orgs/provision":
					_, _ = w.Write([]byte(provisionResponse))
				case "/v2/user", "/v2/orgs/changed-org":
					if tc.changedField != "" {
						if err := config.Update(context.Background(), filename, func(tree *toml.Tree) error {
							tree.SetPath([]string{"deployments", "first", tc.changedField}, tc.changedValue)
							return nil
						}); err != nil {
							t.Error(err)
							w.WriteHeader(http.StatusInternalServerError)
							return
						}
					}
					_, _ = w.Write([]byte(`{"id":"changed-org","name":"Test"}`))
				default:
					t.Errorf("unexpected request: %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()

			original := fmt.Sprintf("active_deployment = 'first'\nfuture_setting = true\n[deployments.first]\nurl = %q\ntoken = 'xapt-first'\norg_id = 'first-org'\nfuture_field = 'keep'\n[deployments.second]\ntoken = 'xapt-second'\n", server.URL)
			require.NoError(t, os.WriteFile(filename, []byte(original), 0o600))
			tree, err := toml.LoadFile(filename)
			require.NoError(t, err)
			stale := &config.Config{ConfigFilePath: filename}
			require.NoError(t, tree.Unmarshal(stale))

			input, err := os.CreateTemp(t.TempDir(), "stdin")
			require.NoError(t, err)
			defer input.Close()
			_, err = input.WriteString("xapt-replacement\n")
			require.NoError(t, err)
			_, err = input.Seek(0, 0)
			require.NoError(t, err)
			previousStdin := os.Stdin
			os.Stdin = input
			defer func() { os.Stdin = previousStdin }()
			cmd := root.NewCmd(&cmdutil.Factory{Config: stale, IO: terminal.NewIO()})
			testutil.SetupCmd(cmd)
			cmd.SetArgs(tc.args)

			var out bytes.Buffer
			require.NoError(t, createCommand(filename, server.URL, &out, "--temporary").Execute())
			recovery, err := filepath.Glob(filepath.Join(filepath.Dir(filename), ".axiom-org-*.json"))
			require.NoError(t, err)
			require.Empty(t, recovery)

			err = cmd.Execute()
			if tc.changedField == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, "no longer matches the validated configuration")
			}
			tree, err = toml.LoadFile(filename)
			require.NoError(t, err)
			require.Equal(t, tc.value, tree.Get(tc.key))
			if tc.changedField != "" {
				require.Equal(t, tc.changedValue, tree.GetPath([]string{"deployments", "first", tc.changedField}))
			}
			require.Equal(t, true, tree.Get("future_setting"))
			require.Equal(t, "keep", tree.Get("deployments.first.future_field"))
			if tc.name == "logout" {
				require.False(t, tree.Has("deployments.second"))
			}
			var saved config.Config
			require.NoError(t, tree.Unmarshal(&saved))
			require.Equal(t, config.Deployment{
				URL: server.URL, Token: "xaat-test-secret", OrganizationID: "test-org",
				ClaimURL: "https://app.axiom.co/orgs/test-org/claim?token=test-claim", ExpiresAt: "2027-01-02T12:00:00Z",
			}, saved.Deployments["test-org"])
		})
	}
}
