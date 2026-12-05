// Package agents implements the "mim agents" subcommand.
package agents

import (
	"cmp"
	"fmt"
	"os/exec"

	"github.com/spf13/cobra"

	"github.com/nnutter/designet"

	"github.com/nnutter/mim/internal/config"
)

// Options holds the resolved flags for the agents subcommand.
type Options struct {
	ConfigPath string
	ThemeName  string
}

// NewCommand constructs the "mim agents" Cobra command.
func NewCommand() *cobra.Command {
	opts := &Options{}
	return &cobra.Command{
		Use:   "agents",
		Short: "List configured CLI agents and their PATH availability",
		Args:  cobra.NoArgs,
		RunE:  opts.RunE,
	}
}

// RunE executes the agents subcommand.
func (o *Options) RunE(cmd *cobra.Command, _ []string) error {
	cfgPath, err := cmd.Flags().GetString("config")
	if err != nil {
		return fmt.Errorf("read config flag: %w", err)
	}
	themeFlag, err := cmd.Flags().GetString("theme")
	if err != nil {
		return fmt.Errorf("read theme flag: %w", err)
	}
	o.ConfigPath = cfgPath
	o.ThemeName = themeFlag

	cfg, err := config.Load(o.ConfigPath)
	if err != nil {
		return err
	}
	theme, err := designet.Resolve(designet.WithName(cmp.Or(o.ThemeName, cfg.Theme)))
	if err != nil {
		return fmt.Errorf("resolve theme: %w", err)
	}

	styles := theme.Styles()
	tbl := styles.Table.NewTable("ID", "Label", "Model", "Thinking", "Command", "Status")
	for _, id := range cfg.AgentNames() {
		ag := cfg.Agents[id]
		status := styles.Warning.Render("not found")
		if _, lookErr := exec.LookPath(ag.Command); lookErr == nil {
			status = styles.Success.Render("available")
		}
		model := cmp.Or(ag.Model, styles.Muted.Render("(default)"))
		thinking := cmp.Or(ag.Thinking, styles.Muted.Render("(default)"))
		tbl.Row(id, ag.DisplayLabel(id), model, thinking, ag.Command, status)
	}

	_, err = fmt.Fprintln(cmd.OutOrStdout(), tbl.Render())
	return err
}
