package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nnutter/mim/internal/config"
)

func TestLoadDefaultWhenMissing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Equal(t, config.ModeCompare, cfg.Mode)
	assert.Equal(t, []string{"codex", "pi"}, cfg.Researchers)
	assert.Equal(t, "codex", cfg.Synthesizer)
	assert.Contains(t, cfg.Agents, "codex")
	assert.Contains(t, cfg.Agents, "pi")
	assert.Contains(t, cfg.Agents, "claude")
	assert.Contains(t, cfg.Agents, "antigravity")
}

func TestLoadExplicitMissingErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.toml")
	_, err := config.Load(missing)
	require.Error(t, err)
	assert.ErrorContains(t, err, "read config")
}

func TestParseOverridesAndCustomAgents(t *testing.T) {
	raw := `
mode = "synthesize"
theme = "catppuccin-mocha"
researchers = ["codex", "custom"]
synthesizer = "pi"

[agents.codex]
args = ["exec", "--model", "o3"]
model = "o3"
thinking = "HIGH"

[agents.custom]
label = "Local Echo"
command = "cat"
prompt_mode = "stdin"
`
	cfg, err := config.Parse([]byte(raw))
	require.NoError(t, err)
	assert.Equal(t, config.ModeSynthesize, cfg.Mode)
	assert.Equal(t, "catppuccin-mocha", cfg.Theme)
	assert.Equal(t, []string{"codex", "custom"}, cfg.Researchers)
	assert.Equal(t, "pi", cfg.Synthesizer)
	assert.Equal(t, []string{"exec", "--model", "o3"}, cfg.Agents["codex"].Args)
	assert.Equal(t, "codex", cfg.Agents["codex"].Command)
	assert.Equal(t, "o3", cfg.Agents["codex"].Model)
	assert.Equal(t, "high", cfg.Agents["codex"].Thinking)
	assert.Equal(t, []string{"--model", "{{model}}"}, cfg.Agents["codex"].ModelArgs)
	assert.Equal(t, []string{"-c", "model_reasoning_effort={{thinking}}"}, cfg.Agents["codex"].ThinkingArgs)
	assert.Equal(t, "Local Echo", cfg.Agents["custom"].DisplayLabel("custom"))
	assert.Equal(t, "cat", cfg.Agents["custom"].Command)
}

func TestParseValidationErrors(t *testing.T) {
	cases := []struct {
		name    string
		toml    string
		wantErr string
	}{
		{
			name:    "invalid mode",
			toml:    `mode = "triple"`,
			wantErr: "invalid mode",
		},
		{
			name:    "too few researchers",
			toml:    `researchers = ["codex"]`,
			wantErr: "at least 2 researchers",
		},
		{
			name:    "unknown researcher",
			toml:    `researchers = ["codex", "ghost"]`,
			wantErr: "unknown researcher",
		},
		{
			name:    "unknown synthesizer",
			toml:    `synthesizer = "ghost"`,
			wantErr: "unknown synthesizer",
		},
		{
			name: "missing command on custom agent",
			toml: `
[agents.empty]
kind = "cli"
`,
			wantErr: "command must not be empty",
		},
		{
			name: "invalid prompt mode",
			toml: `
[agents.bad]
command = "echo"
prompt_mode = "file"
`,
			wantErr: "invalid prompt_mode",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse([]byte(tc.toml))
			require.Error(t, err)
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestStarterTOMLIsValid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	require.NoError(t, os.WriteFile(path, []byte(config.StarterTOML()), 0o600))

	cfg, err := config.Load(path)
	require.NoError(t, err)
	assert.Equal(t, config.ModeCompare, cfg.Mode)
}
