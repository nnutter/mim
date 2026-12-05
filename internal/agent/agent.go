// Package agent defines the pluggable interface and streaming events for
// consulting AI agents and models.
package agent

import (
	"context"
	"strings"
)

// Role identifies the speaker of a message in an agent conversation history.
type Role string

const (
	// RoleUser is a prompt sent by the user.
	RoleUser Role = "user"
	// RoleAssistant is a Markdown response produced by an agent.
	RoleAssistant Role = "assistant"
)

// Message represents a single turn in an agent's conversation history.
type Message struct {
	Role    Role
	Content string
}

// Request carries a prompt, optional prior conversation history, optional
// per-request model/thinking overrides, and an optional system/formatting
// instruction for a single agent run.
type Request struct {
	Prompt            string
	History           []Message
	Model             string
	Thinking          string
	SystemInstruction string
}

// Event is a sealed sum type for streaming output emitted by a [Runner].
//
//sumtype:decl
type Event interface {
	agentEvent()
}

// ChunkEvent carries an incremental slice of Markdown text from the agent.
type ChunkEvent struct {
	Text string
}

func (ChunkEvent) agentEvent() {}

// DoneEvent signals that the agent finished and carries the full response.
type DoneEvent struct {
	FullText string
}

func (DoneEvent) agentEvent() {}

// ErrorEvent signals that the agent run failed.
type ErrorEvent struct {
	Err error
}

func (ErrorEvent) agentEvent() {}

// Runner executes a prompt against a single model or CLI agent.
type Runner interface {
	ID() string
	Label() string
	Run(ctx context.Context, req Request, emit func(Event)) error
}

// FormatPrompt renders req into a single self-contained prompt string suitable
// for stateless or CLI-based agents that do not manage server-side sessions.
func FormatPrompt(req Request) string {
	var b strings.Builder
	if instr := strings.TrimSpace(req.SystemInstruction); instr != "" {
		b.WriteString(instr)
		b.WriteString("\n\n")
	}
	if len(req.History) > 0 {
		b.WriteString("Previous conversation:\n\n")
		for _, msg := range req.History {
			writeHistoryMessage(&b, msg)
		}
		b.WriteString("Follow-up prompt:\n")
	}
	b.WriteString(strings.TrimSpace(req.Prompt))
	return b.String()
}

func writeHistoryMessage(b *strings.Builder, msg Message) {
	switch msg.Role {
	case RoleUser:
		b.WriteString("User:\n")
	case RoleAssistant:
		b.WriteString("Assistant:\n")
	default:
		b.WriteString(string(msg.Role))
		b.WriteString(":\n")
	}
	b.WriteString(strings.TrimSpace(msg.Content))
	b.WriteString("\n\n")
}
