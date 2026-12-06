package config_test

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cfgcmd "github.com/nnutter/mim/internal/cmd/mim/config"
)

func newTestRoot() *cobra.Command {
	root := &cobra.Command{Use: "mim"}
	root.PersistentFlags().String("config", "", "config path")
	root.PersistentFlags().String("theme", "", "theme name")
	root.AddCommand(cfgcmd.NewCommand())
	return root
}

func TestConfigInitAndShow(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "mim", "config.toml")

	root := newTestRoot()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"config", "init", "--config", cfgPath})
	require.NoError(t, root.ExecuteContext(t.Context()))
	assert.Contains(t, out.String(), cfgPath)

	// Refuses overwrite without --force.
	root = newTestRoot()
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"config", "init", "--config", cfgPath})
	err := root.ExecuteContext(t.Context())
	require.Error(t, err)
	require.ErrorContains(t, err, "already exists")

	// Show prints resolved TOML.
	out.Reset()
	root = newTestRoot()
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"config", "show", "--config", cfgPath})
	require.NoError(t, root.ExecuteContext(t.Context()))
	assert.Contains(t, out.String(), `mode = "compare"`)
	assert.Contains(t, out.String(), `researchers = ["codex", "pi"]`)
}
