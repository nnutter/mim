package agents_test

import (
	"bytes"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nnutter/mim/internal/cmd/mim/agents"
)

func TestAgentsCommandListsConfiguredAgents(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	root := &cobra.Command{Use: "mim"}
	root.PersistentFlags().String("config", "", "config path")
	root.PersistentFlags().String("theme", "", "theme name")
	root.AddCommand(agents.NewCommand())

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"agents"})

	require.NoError(t, root.ExecuteContext(t.Context()))
	plain := ansi.Strip(out.String())
	assert.Contains(t, plain, "Model")
	assert.Contains(t, plain, "Thinking")
	assert.Contains(t, plain, "codex")
	assert.Contains(t, plain, "pi")
	assert.Contains(t, plain, "claude")
	assert.Contains(t, plain, "antigravity")
}
