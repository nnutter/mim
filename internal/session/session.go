// Package session manages multi-agent consultation state for compare (2-pane)
// and synthesize (3-pane) modes, including multi-select follow-up prompts.
package session

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nnutter/mim/internal/agent"
	"github.com/nnutter/mim/internal/config"
)

// PaneRole identifies whether a pane acts as a researcher or synthesizer.
type PaneRole string

const (
	// RoleResearcher receives the user's research prompts directly.
	RoleResearcher PaneRole = "researcher"
	// RoleSynthesizer integrates responses from the researcher panes.
	RoleSynthesizer PaneRole = "synthesizer"
)

// Status describes the lifecycle state of a pane.
type Status string

const (
	StatusIdle     Status = "idle"
	StatusRunning  Status = "running"
	StatusDone     Status = "done"
	StatusError    Status = "error"
	StatusCanceled Status = "canceled"
)

// ThinkingLevels defines the cycle order for interactive thinking/effort
// level adjustments. The empty string represents the CLI's built-in default.
var ThinkingLevels = []string{"", "low", "medium", "high", "xhigh", "max", "off"}

// AgentSpec describes the identity and model settings of an agent assigned to
// a pane.
type AgentSpec struct {
	ID       string
	Label    string
	Model    string
	Thinking string
}

// Turn records one prompt/response exchange for a single pane.
type Turn struct {
	Prompt    string
	Response  string
	Err       error
	StartedAt time.Time
	Duration  time.Duration
}

func (t Turn) hasResponse() bool {
	if t.Err != nil {
		return false
	}
	return strings.TrimSpace(t.Response) != ""
}

// Pane holds the conversation state and follow-up selection for one agent.
type Pane struct {
	Index       int
	ID          string
	Label       string
	Model       string
	Thinking    string
	Role        PaneRole
	Status      Status
	Turns       []Turn
	Streaming   string
	Selected    bool
	ActiveRunID uint64
}

// History returns completed prompt/response turns formatted as agent messages.
func (p *Pane) History() []agent.Message {
	msgs := make([]agent.Message, 0, len(p.Turns)*2)
	for _, turn := range p.Turns {
		if !turn.hasResponse() {
			continue
		}
		msgs = append(msgs,
			agent.Message{Role: agent.RoleUser, Content: turn.Prompt},
			agent.Message{Role: agent.RoleAssistant, Content: turn.Response},
		)
	}
	return msgs
}

// LatestResponse returns the most recent successful response text for this pane.
func (p *Pane) LatestResponse() string {
	for _, turn := range slices.Backward(p.Turns) {
		if turn.hasResponse() {
			return turn.Response
		}
	}
	return ""
}

// Markdown renders the pane's conversation history and any active streaming
// output as a single Markdown document suitable for Glamour rendering.
func (p *Pane) Markdown() string {
	var b strings.Builder
	for i, turn := range p.Turns {
		if i > 0 {
			b.WriteString("\n---\n\n")
		}
		writeTurnMarkdown(&b, turn, p.isStreamingTurn(i), p.Streaming)
	}
	return b.String()
}

// ModelSummary returns a compact display string for the pane's configured
// model and thinking/effort level.
func (p *Pane) ModelSummary() string {
	model := cmp.Or(strings.TrimSpace(p.Model), "default")
	thinking := strings.TrimSpace(p.Thinking)
	if thinking == "" {
		return model
	}
	return model + " · " + thinking
}

func (p *Pane) isRunning(runID uint64) bool {
	if p.Status != StatusRunning {
		return false
	}
	return p.ActiveRunID == runID
}

func (p *Pane) isStreamingTurn(idx int) bool {
	if p.Status != StatusRunning {
		return false
	}
	return idx == len(p.Turns)-1
}

// Dispatch describes an agent invocation that the caller should execute.
type Dispatch struct {
	PaneIndex int
	RunID     uint64
	Request   agent.Request
}

// Session coordinates multi-agent research turns, target selection, and
// automatic synthesis.
type Session struct {
	mode              config.Mode
	synthesisPrompt   string
	panes             []*Pane
	initialSubmitted  bool
	lastInitialPrompt string
	autoSynthPending  bool
	nextRunID         uint64
	now               func() time.Time
}

// AnyRunning reports whether any visible pane currently has an active run.
func (s *Session) AnyRunning() bool {
	for _, pane := range s.VisiblePanes() {
		if pane.Status == StatusRunning {
			return true
		}
	}
	return false
}

// AppendChunk appends streamed output to a running pane if runID matches the
// pane's active run.
func (s *Session) AppendChunk(paneIdx int, runID uint64, text string) bool {
	pane, ok := s.Pane(paneIdx)
	if !ok {
		return false
	}
	if !pane.isRunning(runID) {
		return false
	}
	pane.Streaming += text
	return true
}

// CancelAll marks all currently running panes as canceled and disarms pending
// auto-synthesis.
func (s *Session) CancelAll() {
	s.autoSynthPending = false
	for _, pane := range s.panes {
		if pane.Status != StatusRunning {
			continue
		}
		pane.Status = StatusCanceled
		pane.ActiveRunID = 0
		if len(pane.Turns) > 0 {
			turn := &pane.Turns[len(pane.Turns)-1]
			turn.Duration = s.now().Sub(turn.StartedAt)
			if pane.Streaming != "" {
				turn.Response = pane.Streaming
			}
		}
		pane.Streaming = ""
	}
}

// CycleThinking advances the thinking/effort level for paneIdx through
// [ThinkingLevels] and returns the new value.
func (s *Session) CycleThinking(paneIdx int) string {
	pane, ok := s.Pane(paneIdx)
	if !ok {
		return ""
	}
	cur := strings.ToLower(strings.TrimSpace(pane.Thinking))
	idx := slices.Index(ThinkingLevels, cur)
	next := ThinkingLevels[(idx+1)%len(ThinkingLevels)]
	pane.Thinking = next
	return next
}

// FinishPane completes an active run for paneIdx and returns an automatic
// synthesis dispatch if both researchers finished in synthesize mode.
func (s *Session) FinishPane(paneIdx int, runID uint64, fullText string, runErr error) *Dispatch {
	pane, ok := s.Pane(paneIdx)
	if !ok {
		return nil
	}
	if !pane.isRunning(runID) {
		return nil
	}

	turn := &pane.Turns[len(pane.Turns)-1]
	turn.Duration = s.now().Sub(turn.StartedAt)
	pane.Streaming = ""

	if runErr != nil {
		turn.Err = runErr
		pane.Status = StatusError
	} else {
		turn.Response = fullText
		pane.Status = StatusDone
	}

	if s.shouldAutoSynthesize() {
		dispatch, ok := s.TriggerSynthesis("")
		if ok {
			return &dispatch
		}
	}
	return nil
}

// HasSubmitted reports whether an initial prompt has been dispatched.
func (s *Session) HasSubmitted() bool {
	return s.initialSubmitted
}

// Mode returns the active consultation mode.
func (s *Session) Mode() config.Mode {
	return s.mode
}

// Pane returns the pane at idx and reports whether idx is in range.
func (s *Session) Pane(idx int) (*Pane, bool) {
	if idx < 0 {
		return nil, false
	}
	if idx >= len(s.panes) {
		return nil, false
	}
	return s.panes[idx], true
}

// SelectAllTargets selects all currently visible panes for the next follow-up.
func (s *Session) SelectAllTargets() {
	for _, pane := range s.VisiblePanes() {
		pane.Selected = true
	}
}

// SelectedTargets returns the visible panes currently selected for follow-ups.
func (s *Session) SelectedTargets() []*Pane {
	selected := make([]*Pane, 0, len(s.panes))
	for _, pane := range s.VisiblePanes() {
		if pane.Selected {
			selected = append(selected, pane)
		}
	}
	return selected
}

// SetMode switches between compare and synthesize modes while preserving
// existing pane histories.
func (s *Session) SetMode(mode config.Mode) {
	s.mode = mode
	if mode == config.ModeCompare {
		s.panes[2].Selected = false
		s.autoSynthPending = false
	}
}

// SetPaneAgent replaces the agent identity and default model/thinking settings
// assigned to paneIdx.
func (s *Session) SetPaneAgent(paneIdx int, spec AgentSpec) bool {
	pane, ok := s.Pane(paneIdx)
	if !ok {
		return false
	}
	pane.ID = spec.ID
	pane.Label = cmp.Or(strings.TrimSpace(spec.Label), spec.ID)
	pane.Model = strings.TrimSpace(spec.Model)
	pane.Thinking = strings.TrimSpace(spec.Thinking)
	return true
}

// SetPaneModel sets the model override for paneIdx. An empty string reverts to
// the CLI's default model.
func (s *Session) SetPaneModel(paneIdx int, model string) bool {
	pane, ok := s.Pane(paneIdx)
	if !ok {
		return false
	}
	pane.Model = strings.TrimSpace(model)
	return true
}

// Submit starts a new prompt turn.
//
// The first prompt is always sent to both researchers (and arms automatic
// synthesis in synthesize mode). Subsequent prompts are sent only to currently
// selected panes.
func (s *Session) Submit(prompt string) []Dispatch {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return []Dispatch{}
	}

	if !s.initialSubmitted {
		return s.submitInitial(prompt)
	}
	return s.submitFollowUp(prompt)
}

// ToggleMode switches between compare and synthesize modes.
func (s *Session) ToggleMode() config.Mode {
	if s.mode == config.ModeCompare {
		s.SetMode(config.ModeSynthesize)
	} else {
		s.SetMode(config.ModeCompare)
	}
	return s.mode
}

// ToggleTarget toggles follow-up target selection for a visible pane index.
func (s *Session) ToggleTarget(idx int) bool {
	visible := s.VisiblePanes()
	if idx < 0 {
		return false
	}
	if idx >= len(visible) {
		return false
	}
	visible[idx].Selected = !visible[idx].Selected
	return visible[idx].Selected
}

// TriggerSynthesis explicitly starts the synthesizer pane using the latest
// researcher responses and an optional extra instruction.
func (s *Session) TriggerSynthesis(instruction string) (Dispatch, bool) {
	if s.mode != config.ModeSynthesize {
		return Dispatch{}, false
	}
	if !s.hasAnyResearcherResponse() {
		return Dispatch{}, false
	}
	s.autoSynthPending = false
	displayPrompt := cmp.Or(strings.TrimSpace(instruction), "Synthesize latest responses")
	req := s.buildSynthesisRequest(instruction)
	return s.startPane(2, displayPrompt, req), true
}

// VisiblePanes returns the panes shown in the active mode (2 for compare, 3 for
// synthesize).
func (s *Session) VisiblePanes() []*Pane {
	if s.mode == config.ModeSynthesize {
		return s.panes
	}
	return s.panes[:2]
}

func (s *Session) buildFollowUpRequest(pane *Pane, prompt string) agent.Request {
	if pane.Role == RoleSynthesizer {
		if len(pane.History()) == 0 {
			return s.buildSynthesisRequest(prompt)
		}
	}
	return agent.Request{
		Prompt:  prompt,
		History: pane.History(),
	}
}

func (s *Session) buildSynthesisRequest(instruction string) agent.Request {
	var b strings.Builder
	b.WriteString(s.synthesisPrompt)
	b.WriteString("\n\n")
	if s.lastInitialPrompt != "" {
		b.WriteString("Original prompt:\n")
		b.WriteString(s.lastInitialPrompt)
		b.WriteString("\n\n")
	}
	for i := range 2 {
		pane := s.panes[i]
		resp := pane.LatestResponse()
		if resp == "" {
			continue
		}
		fmt.Fprintf(&b, "## Response from %s\n\n%s\n\n", pane.Label, resp)
	}
	if extra := strings.TrimSpace(instruction); extra != "" {
		b.WriteString("Additional user instruction:\n")
		b.WriteString(extra)
		b.WriteString("\n")
	}
	return agent.Request{
		Prompt:  b.String(),
		History: s.panes[2].History(),
	}
}

func (s *Session) hasAnyResearcherResponse() bool {
	if s.panes[0].LatestResponse() != "" {
		return true
	}
	return s.panes[1].LatestResponse() != ""
}

func (s *Session) researchersRunning() bool {
	if s.panes[0].Status == StatusRunning {
		return true
	}
	return s.panes[1].Status == StatusRunning
}

func (s *Session) shouldAutoSynthesize() bool {
	if !s.autoSynthPending {
		return false
	}
	if s.mode != config.ModeSynthesize {
		return false
	}
	if s.researchersRunning() {
		return false
	}
	if !s.hasAnyResearcherResponse() {
		s.autoSynthPending = false
		return false
	}
	return true
}

func (s *Session) startPane(idx int, displayPrompt string, req agent.Request) Dispatch {
	s.nextRunID++
	runID := s.nextRunID

	pane := s.panes[idx]
	req.Model = cmp.Or(strings.TrimSpace(req.Model), strings.TrimSpace(pane.Model))
	req.Thinking = cmp.Or(strings.TrimSpace(req.Thinking), strings.TrimSpace(pane.Thinking))

	pane.Status = StatusRunning
	pane.Streaming = ""
	pane.ActiveRunID = runID
	pane.Turns = append(pane.Turns, Turn{
		Prompt:    displayPrompt,
		StartedAt: s.now(),
	})

	return Dispatch{
		PaneIndex: idx,
		RunID:     runID,
		Request:   req,
	}
}

func (s *Session) submitFollowUp(prompt string) []Dispatch {
	targets := s.SelectedTargets()
	if len(targets) == 0 {
		return []Dispatch{}
	}

	dispatches := make([]Dispatch, 0, len(targets))
	for _, pane := range targets {
		req := s.buildFollowUpRequest(pane, prompt)
		dispatches = append(dispatches, s.startPane(pane.Index, prompt, req))
	}
	return dispatches
}

func (s *Session) submitInitial(prompt string) []Dispatch {
	s.initialSubmitted = true
	s.lastInitialPrompt = prompt
	s.autoSynthPending = s.mode == config.ModeSynthesize

	dispatches := make([]Dispatch, 0, 2)
	for i := range 2 {
		dispatches = append(dispatches, s.startPane(i, prompt, agent.Request{
			Prompt: prompt,
		}))
	}
	return dispatches
}

// New creates a Session with two researcher panes and one synthesizer pane.
func New(mode config.Mode, synthesisPrompt string, researchers [2]AgentSpec, synthesizer AgentSpec) *Session {
	synthPrompt := cmp.Or(strings.TrimSpace(synthesisPrompt), config.DefaultSynthesisPrompt)
	panes := []*Pane{
		{
			Index:    0,
			ID:       researchers[0].ID,
			Label:    cmp.Or(researchers[0].Label, researchers[0].ID),
			Model:    strings.TrimSpace(researchers[0].Model),
			Thinking: strings.TrimSpace(researchers[0].Thinking),
			Role:     RoleResearcher,
			Status:   StatusIdle,
			Selected: true,
		},
		{
			Index:    1,
			ID:       researchers[1].ID,
			Label:    cmp.Or(researchers[1].Label, researchers[1].ID),
			Model:    strings.TrimSpace(researchers[1].Model),
			Thinking: strings.TrimSpace(researchers[1].Thinking),
			Role:     RoleResearcher,
			Status:   StatusIdle,
			Selected: true,
		},
		{
			Index:    2,
			ID:       synthesizer.ID,
			Label:    cmp.Or(synthesizer.Label, synthesizer.ID),
			Model:    strings.TrimSpace(synthesizer.Model),
			Thinking: strings.TrimSpace(synthesizer.Thinking),
			Role:     RoleSynthesizer,
			Status:   StatusIdle,
			Selected: false,
		},
	}
	return &Session{
		mode:            mode,
		synthesisPrompt: synthPrompt,
		panes:           panes,
		now:             time.Now,
	}
}

func writeTurnMarkdown(b *strings.Builder, turn Turn, isStreaming bool, streaming string) {
	if prompt := strings.TrimSpace(turn.Prompt); prompt != "" {
		b.WriteString("> **Prompt:** ")
		b.WriteString(strings.ReplaceAll(prompt, "\n", "\n> "))
		b.WriteString("\n\n")
	}
	if isStreaming {
		if strings.TrimSpace(streaming) == "" {
			b.WriteString("_Thinking..._\n")
			return
		}
		b.WriteString(streaming)
		return
	}
	if turn.Err != nil {
		fmt.Fprintf(b, "**Error:** %s\n", turn.Err.Error())
		return
	}
	b.WriteString(turn.Response)
}
