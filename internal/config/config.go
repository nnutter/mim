// Package config loads and validates TOML configuration and built-in CLI
// agent presets for mim.
package config

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// Mode selects how mim arranges and coordinates agents.
type Mode string

const (
	// ModeCompare sends the prompt to two researchers side by side.
	ModeCompare Mode = "compare"
	// ModeSynthesize sends the prompt to two researchers and integrates their
	// responses with a third synthesizer agent.
	ModeSynthesize Mode = "synthesize"
)

// PromptMode selects how a CLI agent receives its prompt text.
type PromptMode string

const (
	// PromptModeStdin writes the prompt to the subprocess standard input.
	PromptModeStdin PromptMode = "stdin"
	// PromptModeArg appends the prompt as the final command-line argument.
	PromptModeArg PromptMode = "arg"
)

// DefaultMarkdownInstruction is prepended to prompts unless overridden.
const DefaultMarkdownInstruction = "Respond in well-structured Markdown."

// DefaultSynthesisPrompt is used when no custom synthesis_prompt is configured.
const DefaultSynthesisPrompt = "Synthesize the following research responses into a single, clear, well-structured Markdown answer. Highlight areas of agreement, resolve or note key disagreements, and preserve the strongest supporting details."

// AgentConfig defines how to invoke a single research or synthesis agent.
type AgentConfig struct {
	Label               string            `toml:"label"`
	Kind                string            `toml:"kind"`
	Command             string            `toml:"command"`
	Args                []string          `toml:"args"`
	Model               string            `toml:"model"`
	ModelArgs           []string          `toml:"model_args"`
	Thinking            string            `toml:"thinking"`
	ThinkingArgs        []string          `toml:"thinking_args"`
	Env                 map[string]string `toml:"env"`
	PromptMode          PromptMode        `toml:"prompt_mode"`
	MarkdownInstruction string            `toml:"markdown_instruction"`
}

// DisplayLabel returns the configured label or falls back to id.
func (a AgentConfig) DisplayLabel(id string) string {
	return cmp.Or(strings.TrimSpace(a.Label), id)
}

// Config holds the resolved configuration for a mim session.
type Config struct {
	Mode            Mode                   `toml:"mode"`
	Theme           string                 `toml:"theme"`
	Researchers     []string               `toml:"researchers"`
	Synthesizer     string                 `toml:"synthesizer"`
	SynthesisPrompt string                 `toml:"synthesis_prompt"`
	Agents          map[string]AgentConfig `toml:"agents"`
}

// AgentNames returns the sorted list of all configured agent IDs.
func (c Config) AgentNames() []string {
	return slices.Sorted(maps.Keys(c.Agents))
}

// Validate checks that the configuration is coherent and runnable.
func (c Config) Validate() error {
	if err := c.validateMode(); err != nil {
		return err
	}
	if err := c.validateRoles(); err != nil {
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(c.Agents)) {
		if err := validateAgent(id, c.Agents[id]); err != nil {
			return err
		}
	}
	return nil
}

func (c Config) requiresSynthesizer() bool {
	if c.Mode == ModeSynthesize {
		return true
	}
	return strings.TrimSpace(c.Synthesizer) != ""
}

func (c Config) validateAgentRef(role, id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("%s agent must not be empty", role)
	}
	if _, ok := c.Agents[id]; !ok {
		return fmt.Errorf("unknown %s agent %q", role, id)
	}
	return nil
}

func (c Config) validateMode() error {
	switch c.Mode {
	case ModeCompare, ModeSynthesize:
		return nil
	default:
		return fmt.Errorf("invalid mode %q: expected %q or %q", c.Mode, ModeCompare, ModeSynthesize)
	}
}

func (c Config) validateRoles() error {
	if len(c.Researchers) < 2 {
		return fmt.Errorf("at least 2 researchers are required, got %d", len(c.Researchers))
	}
	for _, id := range c.Researchers {
		if err := c.validateAgentRef("researcher", id); err != nil {
			return err
		}
	}
	if c.requiresSynthesizer() {
		if err := c.validateAgentRef("synthesizer", c.Synthesizer); err != nil {
			return err
		}
	}
	return nil
}

// BuiltinAgents returns the default CLI agent presets.
func BuiltinAgents() map[string]AgentConfig {
	return map[string]AgentConfig{
		"codex": {
			Label:        "codex",
			Kind:         "cli",
			Command:      "codex",
			Args:         []string{"exec", "--skip-git-repo-check"},
			ModelArgs:    []string{"--model", "{{model}}"},
			ThinkingArgs: []string{"-c", "model_reasoning_effort={{thinking}}"},
			PromptMode:   PromptModeStdin,
		},
		"pi": {
			Label:        "pi",
			Kind:         "cli",
			Command:      "pi",
			Args:         []string{"--print"},
			ModelArgs:    []string{"--model", "{{model}}"},
			ThinkingArgs: []string{"--thinking", "{{thinking}}"},
			PromptMode:   PromptModeStdin,
		},
		"claude": {
			Label:        "claude",
			Kind:         "cli",
			Command:      "claude",
			Args:         []string{"-p"},
			ModelArgs:    []string{"--model", "{{model}}"},
			ThinkingArgs: []string{"--effort", "{{thinking}}"},
			PromptMode:   PromptModeStdin,
		},
		"antigravity": {
			Label:        "antigravity",
			Kind:         "cli",
			Command:      "antigravity",
			Args:         []string{"--print"},
			ModelArgs:    []string{"--model", "{{model}}"},
			ThinkingArgs: []string{"--effort", "{{thinking}}"},
			PromptMode:   PromptModeStdin,
		},
	}
}

// Default returns a valid Config populated with built-in CLI agent presets.
func Default() Config {
	return Config{
		Mode:            ModeCompare,
		Researchers:     []string{"codex", "pi"},
		Synthesizer:     "codex",
		SynthesisPrompt: DefaultSynthesisPrompt,
		Agents:          BuiltinAgents(),
	}
}

// DefaultPath returns the default TOML config file path using XDG_CONFIG_HOME
// or ~/.config/mim/config.toml.
func DefaultPath() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "mim", "config.toml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "mim", "config.toml"), nil
}

// Load reads and merges a TOML config file over [Default].
//
// When path is empty, Load checks [DefaultPath] and returns [Default] if the
// file does not exist. When path is explicit, a missing file returns an error.
func Load(path string) (Config, error) {
	explicit := strings.TrimSpace(path) != ""
	if !explicit {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return Config{}, err
		}
	}

	// #nosec G304 -- config path is explicitly provided by the user or XDG config dir.
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if !explicit && errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}

	return Parse(data)
}

// Parse decodes TOML bytes on top of [Default] and validates the result.
func Parse(data []byte) (Config, error) {
	cfg := Default()
	var raw Config
	if err := toml.Unmarshal(data, &raw); err != nil {
		return Config{}, fmt.Errorf("parse config TOML: %w", err)
	}

	if raw.Mode != "" {
		cfg.Mode = Mode(strings.ToLower(strings.TrimSpace(string(raw.Mode))))
	}
	if strings.TrimSpace(raw.Theme) != "" {
		cfg.Theme = strings.TrimSpace(raw.Theme)
	}
	if len(raw.Researchers) > 0 {
		cfg.Researchers = slices.Clone(raw.Researchers)
	}
	if strings.TrimSpace(raw.Synthesizer) != "" {
		cfg.Synthesizer = strings.TrimSpace(raw.Synthesizer)
	}
	if strings.TrimSpace(raw.SynthesisPrompt) != "" {
		cfg.SynthesisPrompt = strings.TrimSpace(raw.SynthesisPrompt)
	}

	for id, override := range raw.Agents {
		base := cfg.Agents[id]
		cfg.Agents[id] = mergeAgent(base, override)
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func mergeAgent(base, override AgentConfig) AgentConfig {
	merged := base
	merged.Label = cmp.Or(strings.TrimSpace(override.Label), merged.Label)
	merged.Kind = cmp.Or(strings.ToLower(strings.TrimSpace(override.Kind)), merged.Kind, "cli")
	merged.Command = cmp.Or(strings.TrimSpace(override.Command), merged.Command)
	merged.Model = cmp.Or(strings.TrimSpace(override.Model), merged.Model)
	merged.Thinking = cmp.Or(strings.ToLower(strings.TrimSpace(override.Thinking)), merged.Thinking)
	merged.MarkdownInstruction = cmp.Or(strings.TrimSpace(override.MarkdownInstruction), merged.MarkdownInstruction)
	merged.PromptMode = PromptMode(cmp.Or(
		strings.ToLower(strings.TrimSpace(string(override.PromptMode))),
		string(merged.PromptMode),
		string(PromptModeStdin),
	))
	merged.Args = overrideSlice(merged.Args, override.Args)
	merged.ModelArgs = overrideSlice(merged.ModelArgs, override.ModelArgs)
	merged.ThinkingArgs = overrideSlice(merged.ThinkingArgs, override.ThinkingArgs)
	if len(override.Env) > 0 {
		merged.Env = mergeEnv(merged.Env, override.Env)
	}
	return merged
}

func overrideSlice(base, override []string) []string {
	if override != nil {
		return slices.Clone(override)
	}
	return base
}

func mergeEnv(base, override map[string]string) map[string]string {
	env := maps.Clone(base)
	if env == nil {
		env = make(map[string]string, len(override))
	}
	maps.Copy(env, override)
	return env
}

func validateAgent(id string, agent AgentConfig) error {
	kind := cmp.Or(agent.Kind, "cli")
	if kind != "cli" {
		return fmt.Errorf("agent %q: unsupported kind %q", id, kind)
	}
	if strings.TrimSpace(agent.Command) == "" {
		return fmt.Errorf("agent %q: command must not be empty", id)
	}
	switch cmp.Or(agent.PromptMode, PromptModeStdin) {
	case PromptModeStdin, PromptModeArg:
	default:
		return fmt.Errorf("agent %q: invalid prompt_mode %q", id, agent.PromptMode)
	}
	return nil
}

// StarterTOML returns a documented starter TOML configuration file.
func StarterTOML() string {
	return `# mim configuration
# Consultation mode: "compare" (2 panes) or "synthesize" (3 panes)
mode = "compare"

# Optional designet theme name (defaults to DESIGNET_THEME or "ansi")
# theme = "catppuccin-mocha"

# Default researcher agents (2 panes) and synthesizer agent (3rd pane)
researchers = ["codex", "pi"]
synthesizer = "codex"

# Built-in presets exist for antigravity, claude, codex, and pi.
# Override or add custom CLI agents below:
#
# [agents.codex]
# command = "codex"
# args = ["exec", "--skip-git-repo-check"]
# model = "o3"
# thinking = "high"
# prompt_mode = "stdin"
#
# [agents.pi]
# command = "pi"
# args = ["--print"]
# model = "anthropic/claude-sonnet-4-5"
# thinking = "medium"
# prompt_mode = "stdin"
`
}
