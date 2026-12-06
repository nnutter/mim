// Package config implements the "mim config" subcommand tree.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/spf13/cobra"

	mimconfig "github.com/nnutter/mim/internal/config"
)

// ShowOptions holds inputs for "mim config show".
type ShowOptions struct {
	ConfigPath string
}

// InitOptions holds inputs for "mim config init".
type InitOptions struct {
	ConfigPath string
	Force      bool
}

// NewCommand constructs the "mim config" parent Cobra command.
func NewCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect or initialize mim configuration",
	}
	cmd.AddCommand(newShowCommand(), newInitCommand())
	return cmd
}

func newShowCommand() *cobra.Command {
	opts := &ShowOptions{}
	return &cobra.Command{
		Use:   "show",
		Short: "Print the effective resolved configuration as TOML",
		Args:  cobra.NoArgs,
		RunE:  opts.RunE,
	}
}

func newInitCommand() *cobra.Command {
	opts := &InitOptions{}
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Write a starter TOML configuration file",
		Args:  cobra.NoArgs,
		RunE:  opts.RunE,
	}
	cmd.Flags().BoolVar(&opts.Force, "force", false, "overwrite an existing config file")
	return cmd
}

// RunE prints the effective configuration as TOML.
func (o *ShowOptions) RunE(cmd *cobra.Command, _ []string) error {
	cfgPath, err := cmd.Flags().GetString("config")
	if err != nil {
		return fmt.Errorf("read config flag: %w", err)
	}
	o.ConfigPath = cfgPath

	cfg, err := mimconfig.Load(o.ConfigPath)
	if err != nil {
		return err
	}
	if err := toml.NewEncoder(cmd.OutOrStdout()).Encode(cfg); err != nil {
		return fmt.Errorf("encode config TOML: %w", err)
	}
	return nil
}

// RunE writes a starter configuration file to the target path.
func (o *InitOptions) RunE(cmd *cobra.Command, _ []string) error {
	cfgPath, err := cmd.Flags().GetString("config")
	if err != nil {
		return fmt.Errorf("read config flag: %w", err)
	}
	o.ConfigPath = strings.TrimSpace(cfgPath)
	if o.ConfigPath == "" {
		o.ConfigPath, err = mimconfig.DefaultPath()
		if err != nil {
			return err
		}
	}

	if err := checkOverwrite(o.ConfigPath, o.Force); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(o.ConfigPath), 0o750); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	if err := os.WriteFile(o.ConfigPath, []byte(mimconfig.StarterTOML()), 0o600); err != nil {
		return fmt.Errorf("write config %q: %w", o.ConfigPath, err)
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "Wrote starter config to %s\n", o.ConfigPath)
	return err
}

func checkOverwrite(path string, force bool) error {
	if force {
		return nil
	}
	_, err := os.Stat(path)
	if err == nil {
		return fmt.Errorf("config file %q already exists (use --force to overwrite)", path)
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("stat config %q: %w", path, err)
}
