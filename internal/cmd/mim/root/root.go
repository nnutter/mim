// Package root implements the root "mim" Cobra command and launches the TUI.
package root

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
	"github.com/spf13/cobra"

	"github.com/nnutter/designet"
	"github.com/nnutter/designet/designetlog"

	"github.com/nnutter/mim/internal/agent"
	"github.com/nnutter/mim/internal/agent/cli"
	"github.com/nnutter/mim/internal/cmd/mim/agents"
	cfgcmd "github.com/nnutter/mim/internal/cmd/mim/config"
	"github.com/nnutter/mim/internal/config"
	"github.com/nnutter/mim/internal/session"
	"github.com/nnutter/mim/internal/tui"
)

// Options holds the flags and positional prompt for the root mim command.
type Options struct {
	ConfigPath  string
	ThemeName   string
	Mode        string
	Agents      []string
	Synthesizer string
	LogFile     string
	Prompt      string
}

// NewCommand constructs the root "mim" Cobra command and registers its
// subcommands.
func NewCommand() *cobra.Command {
	opts := &Options{}
	cmd := &cobra.Command{
		Use:   "mim [prompt]",
		Short: "Consult multiple AI agents simultaneously for research",
		Args:  cobra.MaximumNArgs(1),
		RunE:  opts.RunE,
	}

	cmd.PersistentFlags().StringVar(&opts.ConfigPath, "config", "", "path to TOML config file")
	cmd.PersistentFlags().StringVar(&opts.ThemeName, "theme", "", "designet theme name (overrides DESIGNET_THEME)")

	cmd.Flags().StringVarP(&opts.Mode, "mode", "m", "", "consultation mode: compare (2 panes) or synthesize (3 panes)")
	cmd.Flags().StringSliceVarP(&opts.Agents, "agents", "a", nil, "comma-separated pair of researcher agent IDs")
	cmd.Flags().StringVarP(&opts.Synthesizer, "synthesizer", "s", "", "synthesizer agent ID for 3-pane mode")
	cmd.Flags().StringVar(&opts.LogFile, "log-file", "", "write application logs to this file")

	cmd.AddCommand(
		agents.NewCommand(),
		cfgcmd.NewCommand(),
	)
	return cmd
}

// RunE loads configuration, builds the configured agent runners, and starts
// the interactive Bubble Tea TUI.
func (o *Options) RunE(cmd *cobra.Command, args []string) error {
	if len(args) == 1 {
		o.Prompt = strings.TrimSpace(args[0])
	}

	cfg, err := o.resolveConfig()
	if err != nil {
		return err
	}

	theme, err := designet.Resolve(designet.WithName(cmp.Or(o.ThemeName, cfg.Theme)))
	if err != nil {
		return fmt.Errorf("resolve theme: %w", err)
	}

	logger, cleanup, err := setupLogger(o.LogFile, theme)
	if err != nil {
		return err
	}
	defer cleanup()

	logger.Info("starting mim", "mode", cfg.Mode, "researchers", cfg.Researchers, "synthesizer", cfg.Synthesizer)

	sess, runners := buildSessionAndRunners(cfg)
	model := tui.New(tui.Options{
		Session:       sess,
		Runners:       runners,
		Theme:         theme,
		InitialPrompt: o.Prompt,
	})

	prog := tea.NewProgram(model, tea.WithContext(cmd.Context()))
	if _, err := prog.Run(); err != nil {
		return fmt.Errorf("run TUI: %w", err)
	}
	return nil
}

func (o *Options) resolveConfig() (config.Config, error) {
	cfg, err := config.Load(o.ConfigPath)
	if err != nil {
		return config.Config{}, err
	}
	if mode := strings.TrimSpace(o.Mode); mode != "" {
		cfg.Mode = config.Mode(strings.ToLower(mode))
	}
	if len(o.Agents) > 0 {
		if len(o.Agents) != 2 {
			return config.Config{}, fmt.Errorf("--agents requires exactly 2 agent IDs, got %d", len(o.Agents))
		}
		cfg.Researchers = o.Agents
	}
	if synth := strings.TrimSpace(o.Synthesizer); synth != "" {
		cfg.Synthesizer = synth
	}
	if err := cfg.Validate(); err != nil {
		return config.Config{}, err
	}
	return cfg, nil
}

func buildSessionAndRunners(cfg config.Config) (*session.Session, [3]agent.Runner) {
	r0Cfg := cfg.Agents[cfg.Researchers[0]]
	r1Cfg := cfg.Agents[cfg.Researchers[1]]
	synthID := cmp.Or(cfg.Synthesizer, cfg.Researchers[0])
	synthCfg := cfg.Agents[synthID]

	r0 := cli.New(cfg.Researchers[0], r0Cfg)
	r1 := cli.New(cfg.Researchers[1], r1Cfg)
	r2 := cli.New(synthID, synthCfg)

	sess := session.New(
		cfg.Mode,
		cfg.SynthesisPrompt,
		[2]session.AgentSpec{
			{ID: r0.ID(), Label: r0.Label()},
			{ID: r1.ID(), Label: r1.Label()},
		},
		session.AgentSpec{ID: r2.ID(), Label: r2.Label()},
	)
	return sess, [3]agent.Runner{r0, r1, r2}
}

func setupLogger(logPath string, theme designet.Theme) (*log.Logger, func(), error) {
	if strings.TrimSpace(logPath) == "" {
		logger := log.New(io.Discard)
		return logger, func() {}, nil
	}
	// #nosec G304 -- log file path is explicitly provided by the user via --log-file.
	f, err := os.OpenFile(filepath.Clean(logPath), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, nil, fmt.Errorf("open log file %q: %w", logPath, err)
	}
	logger := log.NewWithOptions(f, log.Options{ReportTimestamp: true})
	logger.SetStyles(designetlog.Styles(theme))
	return logger, func() { _ = f.Close() }, nil
}
