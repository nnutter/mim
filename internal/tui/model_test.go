package tui_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nnutter/designet"

	"github.com/nnutter/mim/internal/agent"
	"github.com/nnutter/mim/internal/config"
	"github.com/nnutter/mim/internal/session"
	"github.com/nnutter/mim/internal/tui"
)

type fakeRunner struct {
	id    string
	label string

	mu       sync.Mutex
	requests []agent.Request
	replyFn  func(req agent.Request) string
}

func (f *fakeRunner) ID() string    { return f.id }
func (f *fakeRunner) Label() string { return f.label }

func (f *fakeRunner) Run(_ context.Context, req agent.Request, emit func(agent.Event)) error {
	f.mu.Lock()
	f.requests = append(f.requests, req)
	fn := f.replyFn
	f.mu.Unlock()

	reply := "# " + f.label + "\n\nResponse to: " + req.Prompt
	if fn != nil {
		reply = fn(req)
	}
	if emit != nil {
		emit(agent.ChunkEvent{Text: reply})
		emit(agent.DoneEvent{FullText: reply})
	}
	return nil
}

func (f *fakeRunner) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func drainCmds(m tea.Model, cmd tea.Cmd) tea.Model {
	if cmd == nil {
		return m
	}
	msg := cmd()
	if msg == nil {
		return m
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			m = drainCmds(m, sub)
		}
		return m
	}
	next, nextCmd := m.Update(msg)
	return drainCmds(next, nextCmd)
}

func newTestTUI(mode config.Mode) (tui.Model, *fakeRunner, *fakeRunner, *fakeRunner) {
	r0 := &fakeRunner{id: "codex", label: "Codex"}
	r1 := &fakeRunner{id: "pi", label: "Pi"}
	r2 := &fakeRunner{id: "synth", label: "Synth"}

	sess := session.New(
		mode,
		"",
		[2]session.AgentSpec{
			{ID: r0.id, Label: r0.label, Model: "o3", Thinking: "high"},
			{ID: r1.id, Label: r1.label, Model: "sonnet", Thinking: "medium"},
		},
		session.AgentSpec{ID: r2.id, Label: r2.label, Model: "o3"},
	)
	model := tui.New(tui.Options{
		Session: sess,
		Runners: [3]agent.Runner{r0, r1, r2},
		AvailableAgents: []tui.AgentOption{
			{Spec: session.AgentSpec{ID: r0.id, Label: r0.label, Model: "o3", Thinking: "high"}, Runner: r0},
			{Spec: session.AgentSpec{ID: r1.id, Label: r1.label, Model: "sonnet", Thinking: "medium"}, Runner: r1},
			{Spec: session.AgentSpec{ID: r2.id, Label: r2.label, Model: "o3"}, Runner: r2},
		},
		Theme: designet.CatppuccinMocha(),
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	return updated.(tui.Model), r0, r1, r2
}

func typeString(m tea.Model, text string) tea.Model {
	for _, r := range text {
		var next tea.Model
		next, _ = m.Update(tea.KeyPressMsg{Text: string(r), Code: r})
		m = next
	}
	return m
}

func TestSynthesizeModeFlowAndTargetedFollowUp(t *testing.T) {
	m, r0, r1, r2 := newTestTUI(config.ModeSynthesize)

	// Prompt starts focused in Insert mode; type a prompt and send via alt+enter.
	var cur tea.Model = typeString(m, "Compare Go and Rust")
	cur, cmd := cur.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt})
	cur = drainCmds(cur, cmd)

	assert.Equal(t, 1, r0.count())
	assert.Equal(t, 1, r1.count())
	assert.Equal(t, 1, r2.count(), "synthesizer should auto-run after both researchers finish")

	plain := ansi.Strip(cur.View().Content)
	assert.Contains(t, plain, "Codex")
	assert.Contains(t, plain, "Pi")
	assert.Contains(t, plain, "Synth")
	assert.Contains(t, plain, "Compare Go and Rust")

	// Deselect target 2 (alt+2) and send a follow-up prompt; only Codex should run.
	cur, _ = cur.Update(tea.KeyPressMsg{Code: '2', Mod: tea.ModAlt})
	cur = typeString(cur, "Explain channels")
	cur, cmd = cur.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt})
	_ = drainCmds(cur, cmd)

	assert.Equal(t, 2, r0.count())
	assert.Equal(t, 1, r1.count())
	assert.Equal(t, 1, r2.count())
}

func TestCompareModeViewAndModeToggle(t *testing.T) {
	m, _, _, _ := newTestTUI(config.ModeCompare)

	plain := ansi.Strip(m.View().Content)
	assert.Contains(t, plain, "COMPARE")
	assert.Contains(t, plain, "[o3 · high]")
	assert.Contains(t, plain, "[sonnet · medium]")
	assert.NotContains(t, plain, "Synth")

	// Exit Insert mode, focus Pane 1 (Tab), and press 't' to cycle thinking level.
	var cur tea.Model = m
	cur, _ = cur.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	cur, _ = cur.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	cur, _ = cur.Update(tea.KeyPressMsg{Text: "t", Code: 't'})
	assert.Contains(t, ansi.Strip(cur.View().Content), "[o3 · xhigh]")

	// Return to Prompt (Shift+Tab) and press 'm' to switch to synthesize mode.
	cur, _ = cur.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	cur, _ = cur.Update(tea.KeyPressMsg{Text: "m", Code: 'm'})

	plain = ansi.Strip(cur.View().Content)
	assert.Contains(t, plain, "SYNTHESIZE")
	assert.Contains(t, plain, "Synth")
	require.NotNil(t, cur.View().Cursor)
}

func TestPromptCursorAlignsWithRenderedText(t *testing.T) {
	m, _, _, _ := newTestTUI(config.ModeCompare)

	initialView := m.View()
	require.NotNil(t, initialView.Cursor)
	startX := initialView.Cursor.X
	startY := initialView.Cursor.Y

	// Type 'a' in Insert mode; cursor should sit immediately to the right of 'a'.
	var cur tea.Model = typeString(m, "a")
	afterView := cur.View()
	require.NotNil(t, afterView.Cursor)
	assert.Equal(t, startY, afterView.Cursor.Y)
	assert.Equal(t, startX+1, afterView.Cursor.X)

	lines := strings.Split(ansi.Strip(afterView.Content), "\n")
	require.Less(t, afterView.Cursor.Y, len(lines))
	row := []rune(lines[afterView.Cursor.Y])
	require.Less(t, afterView.Cursor.X, len(row))
	assert.Equal(t, 'a', row[afterView.Cursor.X-1], "character 'a' should be immediately left of cursor")
}

func TestLongResponseStaysWithinTerminalHeight(t *testing.T) {
	m, r0, r1, _ := newTestTUI(config.ModeCompare)

	var longResp strings.Builder
	longResp.WriteString("# Long Research Report\n\n")
	for range 80 {
		longResp.WriteString("- A long bullet point that wraps across the viewport width to test scrolling and clipping.\n")
	}
	r0.replyFn = func(agent.Request) string { return longResp.String() }
	r1.replyFn = func(agent.Request) string { return longResp.String() }

	var cur tea.Model = typeString(m, "Give me a long report")
	cur, cmd := cur.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt})
	cur = drainCmds(cur, cmd)

	view := cur.View()
	assert.LessOrEqual(t, lipgloss.Height(view.Content), 36, "TUI must fit within terminal height")
	assert.Contains(t, ansi.Strip(view.Content), "Prompt [INSERT]")
	require.NotNil(t, view.Cursor)
	assert.Less(t, view.Cursor.Y, 36, "prompt cursor must remain on screen")
}

func TestCursorColorAvoidsANSIVGAOverride(t *testing.T) {
	assert.Nil(t, tui.NewStyles(designet.ANSI()).VimArea.Cursor.Color)
	assert.Nil(t, tui.NewStyles(designet.CatppuccinMocha().WithoutColor()).VimArea.Cursor.Color)
	assert.Equal(t, designet.CatppuccinMocha().Border.Focused, tui.NewStyles(designet.CatppuccinMocha()).VimArea.Cursor.Color)
}

func TestCycleAgentAndEditModelInTUI(t *testing.T) {
	m, r0, r1, _ := newTestTUI(config.ModeCompare)

	// Focus Pane 1 (Esc -> Tab), press 'c' to cycle agent from Codex to Pi.
	var cur tea.Model = m
	cur, _ = cur.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	cur, _ = cur.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	cur, _ = cur.Update(tea.KeyPressMsg{Text: "c", Code: 'c'})
	assert.Contains(t, ansi.Strip(cur.View().Content), "1: Pi [sonnet · medium]")

	// Press 'M' to edit model, clear and type "gpt-5.4", press Enter.
	cur, _ = cur.Update(tea.KeyPressMsg{Text: "M", Code: 'M'})
	for range 10 {
		cur, _ = cur.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	cur = typeString(cur, "gpt-5.4")
	cur, _ = cur.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Contains(t, ansi.Strip(cur.View().Content), "1: Pi [gpt-5.4 · medium]")

	// Return to Prompt (i), type prompt, submit -> both panes now invoke r1 (Pi)!
	cur, _ = cur.Update(tea.KeyPressMsg{Text: "i", Code: 'i'})
	cur = typeString(cur, "Test switched agent")
	cur, cmd := cur.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt})
	_ = drainCmds(cur, cmd)

	assert.Equal(t, 0, r0.count(), "old Codex runner should not be called after switching pane 1 to Pi")
	assert.Equal(t, 2, r1.count(), "Pi runner should be called for both panes")
}
