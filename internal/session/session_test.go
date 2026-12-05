package session_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nnutter/mim/internal/config"
	"github.com/nnutter/mim/internal/session"
)

func newTestSession(mode config.Mode) *session.Session {
	return session.New(
		mode,
		"",
		[2]session.AgentSpec{
			{ID: "codex", Label: "Codex"},
			{ID: "pi", Label: "Pi"},
		},
		session.AgentSpec{ID: "synth", Label: "Synthesizer"},
	)
}

func mustPane(t *testing.T, sess *session.Session, idx int) *session.Pane {
	t.Helper()
	pane, ok := sess.Pane(idx)
	require.True(t, ok)
	require.NotNil(t, pane)
	return pane
}

func TestCompareModeInitialAndTargetedFollowUp(t *testing.T) {
	sess := newTestSession(config.ModeCompare)
	require.Len(t, sess.VisiblePanes(), 2)

	dispatches := sess.Submit("What is Bubble Tea?")
	require.Len(t, dispatches, 2)
	assert.Equal(t, 0, dispatches[0].PaneIndex)
	assert.Equal(t, 1, dispatches[1].PaneIndex)
	assert.True(t, sess.AnyRunning())

	assert.True(t, sess.AppendChunk(0, dispatches[0].RunID, "# Codex\n"))
	assert.Nil(t, sess.FinishPane(0, dispatches[0].RunID, "# Codex\nAnswer A", nil))
	assert.Nil(t, sess.FinishPane(1, dispatches[1].RunID, "# Pi\nAnswer B", nil))
	assert.False(t, sess.AnyRunning())

	// Deselect pane 1 so follow-up goes only to pane 0.
	sess.ToggleTarget(1)
	followUps := sess.Submit("Expand on commands")
	require.Len(t, followUps, 1)
	assert.Equal(t, 0, followUps[0].PaneIndex)
	require.Len(t, followUps[0].Request.History, 2)
	assert.Equal(t, "What is Bubble Tea?", followUps[0].Request.History[0].Content)
	assert.Equal(t, "# Codex\nAnswer A", followUps[0].Request.History[1].Content)
}

func TestSynthesizeModeAutoTriggersAfterBothResearchersFinish(t *testing.T) {
	sess := newTestSession(config.ModeSynthesize)
	require.Len(t, sess.VisiblePanes(), 3)

	dispatches := sess.Submit("Compare SQLite and DuckDB")
	require.Len(t, dispatches, 2)

	// First researcher finishes: synthesizer must wait for the second.
	synth := sess.FinishPane(0, dispatches[0].RunID, "SQLite is great for OLTP.", nil)
	assert.Nil(t, synth)

	// Second researcher finishes: synthesizer triggers automatically.
	synth = sess.FinishPane(1, dispatches[1].RunID, "DuckDB is great for OLAP.", nil)
	require.NotNil(t, synth)
	assert.Equal(t, 2, synth.PaneIndex)
	assert.Contains(t, synth.Request.Prompt, "Compare SQLite and DuckDB")
	assert.Contains(t, synth.Request.Prompt, "SQLite is great for OLTP.")
	assert.Contains(t, synth.Request.Prompt, "DuckDB is great for OLAP.")

	assert.Nil(t, sess.FinishPane(2, synth.RunID, "Combined synthesis.", nil))
	assert.Equal(t, session.StatusDone, mustPane(t, sess, 2).Status)

	// Follow-up sent only to pane 0 must NOT auto-run synthesizer unless selected.
	sess.ToggleTarget(1)
	followUps := sess.Submit("Dig into concurrency")
	require.Len(t, followUps, 1)
	assert.Equal(t, 0, followUps[0].PaneIndex)
	assert.Nil(t, sess.FinishPane(0, followUps[0].RunID, "WAL mode details.", nil))
	assert.Len(t, mustPane(t, sess, 2).Turns, 1)

	// Explicit manual synthesis picks up the latest response.
	manual, ok := sess.TriggerSynthesis("Focus on concurrency")
	require.True(t, ok)
	assert.Equal(t, 2, manual.PaneIndex)
	assert.Contains(t, manual.Request.Prompt, "WAL mode details.")
	assert.Contains(t, manual.Request.Prompt, "Focus on concurrency")
}

func TestSynthesizeModeRunsEvenIfOneResearcherErrors(t *testing.T) {
	sess := newTestSession(config.ModeSynthesize)
	dispatches := sess.Submit("Test resilience")
	require.Len(t, dispatches, 2)

	assert.Nil(t, sess.FinishPane(0, dispatches[0].RunID, "", errors.New("timeout")))
	synth := sess.FinishPane(1, dispatches[1].RunID, "Surviving answer", nil)
	require.NotNil(t, synth)
	assert.Contains(t, synth.Request.Prompt, "Surviving answer")
}

func TestCancelAllIgnoresStaleEvents(t *testing.T) {
	sess := newTestSession(config.ModeCompare)
	dispatches := sess.Submit("Long query")
	require.Len(t, dispatches, 2)

	assert.True(t, sess.AppendChunk(0, dispatches[0].RunID, "partial"))
	sess.CancelAll()

	pane0 := mustPane(t, sess, 0)
	assert.Equal(t, session.StatusCanceled, pane0.Status)
	assert.False(t, sess.AppendChunk(0, dispatches[0].RunID, "late chunk"))
	assert.Nil(t, sess.FinishPane(0, dispatches[0].RunID, "late done", nil))
	assert.Contains(t, pane0.Markdown(), "partial")
}

func TestModeTogglePreservesHistory(t *testing.T) {
	sess := newTestSession(config.ModeCompare)
	dispatches := sess.Submit("Initial")
	require.Len(t, dispatches, 2)
	sess.FinishPane(0, dispatches[0].RunID, "A", nil)
	sess.FinishPane(1, dispatches[1].RunID, "B", nil)

	assert.Equal(t, config.ModeSynthesize, sess.ToggleMode())
	assert.Len(t, sess.VisiblePanes(), 3)
	assert.Equal(t, "A", mustPane(t, sess, 0).LatestResponse())

	assert.Equal(t, config.ModeCompare, sess.ToggleMode())
	assert.Len(t, sess.VisiblePanes(), 2)
}

func TestModelSummaryAndCycleThinking(t *testing.T) {
	sess := session.New(
		config.ModeCompare,
		"",
		[2]session.AgentSpec{
			{ID: "codex", Label: "Codex", Model: "o3", Thinking: "high"},
			{ID: "pi", Label: "Pi"},
		},
		session.AgentSpec{ID: "synth", Label: "Synth"},
	)

	assert.Equal(t, "o3 · high", mustPane(t, sess, 0).ModelSummary())
	assert.Equal(t, "default", mustPane(t, sess, 1).ModelSummary())

	assert.Equal(t, "low", sess.CycleThinking(1))
	assert.Equal(t, "default · low", mustPane(t, sess, 1).ModelSummary())

	assert.True(t, sess.SetPaneModel(1, "claude-sonnet-4-5"))
	assert.Equal(t, "claude-sonnet-4-5 · low", mustPane(t, sess, 1).ModelSummary())

	assert.True(t, sess.SetPaneAgent(0, session.AgentSpec{
		ID:       "antigravity",
		Label:    "Antigravity",
		Model:    "gemini-3-pro",
		Thinking: "high",
	}))
	assert.Equal(t, "antigravity", mustPane(t, sess, 0).ID)
	assert.Equal(t, "gemini-3-pro · high", mustPane(t, sess, 0).ModelSummary())

	dispatches := sess.Submit("Check model propagation")
	require.Len(t, dispatches, 2)
	assert.Equal(t, "gemini-3-pro", dispatches[0].Request.Model)
	assert.Equal(t, "high", dispatches[0].Request.Thinking)
	assert.Equal(t, "claude-sonnet-4-5", dispatches[1].Request.Model)
	assert.Equal(t, "low", dispatches[1].Request.Thinking)
}
