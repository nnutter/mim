// Package cli implements [agent.Runner] by invoking external CLI agents as
// streaming subprocesses.
package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/nnutter/mim/internal/agent"
	"github.com/nnutter/mim/internal/config"
)

const readChunkSize = 4096

// Runner invokes a configured CLI agent subprocess for each prompt.
type Runner struct {
	id    string
	label string
	cfg   config.AgentConfig
}

// ID returns the configured agent identifier.
func (r *Runner) ID() string {
	return r.id
}

// Label returns the human-readable agent label.
func (r *Runner) Label() string {
	return r.label
}

// Model returns the default configured model name, or empty if CLI default.
func (r *Runner) Model() string {
	return r.cfg.Model
}

// Run invokes the configured CLI command, streams stdout chunks to emit, and
// returns any execution or context error.
func (r *Runner) Run(ctx context.Context, req agent.Request, emit func(agent.Event)) error {
	prompt := r.buildPrompt(req)
	cmd := r.buildCommand(ctx, prompt, req)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return r.fail(emit, fmt.Errorf("create stdout pipe for %s: %w", r.id, err))
	}

	if err := cmd.Start(); err != nil {
		return r.fail(emit, fmt.Errorf("start %s (%s): %w", r.id, r.cfg.Command, err))
	}

	fullText, readErr := streamOutput(stdout, emit)
	waitErr := cmd.Wait()

	if err := classifyRunError(ctx, r.id, readErr, waitErr, stderr.String()); err != nil {
		return r.fail(emit, err)
	}

	if emit != nil {
		emit(agent.DoneEvent{FullText: fullText})
	}
	return nil
}

// Thinking returns the default configured thinking/effort level, or empty if
// CLI default.
func (r *Runner) Thinking() string {
	return r.cfg.Thinking
}

func (r *Runner) buildCommand(ctx context.Context, prompt string, req agent.Request) *exec.Cmd {
	args := slices.Clone(r.cfg.Args)
	model := cmp.Or(strings.TrimSpace(req.Model), strings.TrimSpace(r.cfg.Model))
	if model != "" {
		args = appendExpandedArgs(args, r.cfg.ModelArgs, "{{model}}", model)
	}
	thinking := cmp.Or(strings.TrimSpace(req.Thinking), strings.TrimSpace(r.cfg.Thinking))
	if thinking != "" {
		args = appendExpandedArgs(args, r.cfg.ThinkingArgs, "{{thinking}}", thinking)
	}

	mode := cmp.Or(r.cfg.PromptMode, config.PromptModeStdin)
	if mode == config.PromptModeArg {
		args = append(args, prompt)
	}

	// #nosec G204 -- command and args are configured by the user in mim config.
	cmd := exec.CommandContext(ctx, r.cfg.Command, args...)
	if mode == config.PromptModeStdin {
		cmd.Stdin = strings.NewReader(prompt)
	}
	if len(r.cfg.Env) > 0 {
		cmd.Env = buildEnv(r.cfg.Env)
	}
	return cmd
}

func (r *Runner) buildPrompt(req agent.Request) string {
	req.SystemInstruction = cmp.Or(
		strings.TrimSpace(req.SystemInstruction),
		strings.TrimSpace(r.cfg.MarkdownInstruction),
		config.DefaultMarkdownInstruction,
	)
	return agent.FormatPrompt(req)
}

func (r *Runner) fail(emit func(agent.Event), err error) error {
	if emit != nil {
		emit(agent.ErrorEvent{Err: err})
	}
	return err
}

func appendExpandedArgs(dst, templates []string, placeholder, value string) []string {
	for _, tmpl := range templates {
		dst = append(dst, strings.ReplaceAll(tmpl, placeholder, value))
	}
	return dst
}

// New constructs a CLI [agent.Runner] from id and cfg.
func New(id string, cfg config.AgentConfig) *Runner {
	return &Runner{
		id:    id,
		label: cfg.DisplayLabel(id),
		cfg:   cfg,
	}
}

func buildEnv(extra map[string]string) []string {
	env := os.Environ()
	for _, k := range slices.Sorted(maps.Keys(extra)) {
		env = append(env, k+"="+extra[k])
	}
	return env
}

func streamOutput(r io.Reader, emit func(agent.Event)) (string, error) {
	var out strings.Builder
	buf := make([]byte, readChunkSize)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			chunk := string(buf[:n])
			out.WriteString(chunk)
			if emit != nil {
				emit(agent.ChunkEvent{Text: chunk})
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return out.String(), nil
			}
			return out.String(), err
		}
	}
}

func classifyRunError(ctx context.Context, id string, readErr, waitErr error, stderr string) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("agent %s canceled: %w", id, ctxErr)
	}
	if readErr != nil {
		return fmt.Errorf("read output from %s: %w", id, readErr)
	}
	if waitErr != nil {
		detail := strings.TrimSpace(stderr)
		if detail != "" {
			return fmt.Errorf("agent %s failed: %w: %s", id, waitErr, detail)
		}
		return fmt.Errorf("agent %s failed: %w", id, waitErr)
	}
	return nil
}
