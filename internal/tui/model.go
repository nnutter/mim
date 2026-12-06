// Package tui implements the Bubble Tea v2 interactive terminal interface for
// mim, combining split Glamour-rendered Markdown viewports, Designet theming,
// and Bobler's vimarea prompt editor.
package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/nnutter/bobler/vimarea"
	"github.com/nnutter/designet"

	"github.com/nnutter/mim/internal/agent"
	"github.com/nnutter/mim/internal/config"
	"github.com/nnutter/mim/internal/markdown"
	"github.com/nnutter/mim/internal/session"
)

const (
	focusPrompt  = -1
	promptLines  = 4
	minTermWidth = 40
	minTermLines = 14
)

// AgentOption pairs a pane [session.AgentSpec] with its [agent.Runner] for
// interactive agent switching in the TUI.
type AgentOption struct {
	Spec   session.AgentSpec
	Runner agent.Runner
}

// Options configures a new [Model].
type Options struct {
	Session         *session.Session
	Runners         [3]agent.Runner
	AvailableAgents []AgentOption
	Theme           designet.Theme
	InitialPrompt   string
}

type agentEventMsg struct {
	paneIndex int
	runID     uint64
	event     agent.Event
	ch        <-chan agent.Event
}

type agentStreamClosedMsg struct {
	paneIndex int
	runID     uint64
}

// Model is the root Bubble Tea v2 model for mim.
type Model struct {
	session         *session.Session
	runners         [3]agent.Runner
	availableAgents []AgentOption
	styles          Styles
	keys            KeyMap
	renderer        *markdown.Renderer
	viewports       [3]viewport.Model
	prompt          vimarea.Model
	modelInput      textinput.Model
	editingModel    bool
	spinner         spinner.Model
	help            help.Model
	cancels         map[int]context.CancelFunc
	focus           int
	zoomed          bool
	width           int
	height          int
	panesHeight     int
	paneContentW    [3]int
	initialPrompt   string
}

// Init starts the spinner and dispatches any initial CLI prompt.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spinner.Tick}
	if m.initialPrompt != "" {
		dispatches := m.session.Submit(m.initialPrompt)
		cmds = append(cmds, m.startDispatches(dispatches)...)
		m.syncAllViewports()
	}
	return tea.Batch(cmds...)
}

// Update handles Bubble Tea messages for keyboard input, resizes, and streaming
// agent output.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = max(minTermWidth, msg.Width)
		m.height = max(minTermLines, msg.Height)
		m.layout()
		m.syncAllViewports()
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case agentEventMsg:
		return m.handleAgentEvent(msg)

	case agentStreamClosedMsg:
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

// View renders the header bar, split Markdown panes, vimarea prompt box, and
// help footer, attaching the real terminal cursor when the prompt is focused.
func (m Model) View() tea.View {
	header := m.renderHeader()
	panes := m.renderPanes()
	promptBox := m.renderPrompt()
	footer := m.styles.Footer.Render(m.help.View(m.keys))

	body := lipgloss.JoinVertical(lipgloss.Left, header, panes, promptBox, footer)
	view := tea.NewView(body)
	view.AltScreen = true

	if m.focus == focusPrompt {
		if cur := m.prompt.Cursor(); cur != nil {
			// Offset X by 2 for the prompt box's left border (1) and left padding (1).
			// Offset Y by rendered header + panes height plus top border (1) and prompt title row (1).
			cur.X += 2
			cur.Y += lipgloss.Height(header) + lipgloss.Height(panes) + 2
			view.Cursor = cur
		}
	}
	return view
}

func (m *Model) cancelAllRuns() {
	for idx, cancel := range m.cancels {
		cancel()
		delete(m.cancels, idx)
	}
}

func (m *Model) cycleFocus(delta int) {
	visible := len(m.session.VisiblePanes())
	total := visible + 1 // prompt + visible panes
	cur := m.focus + 1   // map focusPrompt (-1) -> 0
	next := (cur + delta + total) % total
	m.focus = next - 1

	if m.focus == focusPrompt {
		m.prompt.Focus()
	} else {
		m.prompt.Blur()
	}
}

func (m *Model) cyclePaneAgent() {
	if !m.isPaneFocused() {
		return
	}
	if len(m.availableAgents) == 0 {
		return
	}
	pane, ok := m.session.Pane(m.focus)
	if !ok {
		return
	}
	curIdx := -1
	for i, opt := range m.availableAgents {
		if opt.Spec.ID == pane.ID {
			curIdx = i
			break
		}
	}
	next := m.availableAgents[(curIdx+1)%len(m.availableAgents)]
	m.runners[m.focus] = next.Runner
	m.session.SetPaneAgent(m.focus, next.Spec)
}

func (m *Model) finishCancel(paneIdx int) {
	if cancel, ok := m.cancels[paneIdx]; ok {
		cancel()
		delete(m.cancels, paneIdx)
	}
}

func (m *Model) focusPromptInInsert() {
	m.focus = focusPrompt
	m.prompt.SetMode(vimarea.ModeInsert)
	m.prompt.Focus()
}

func (m Model) handleAgentEvent(msg agentEventMsg) (tea.Model, tea.Cmd) {
	switch ev := msg.event.(type) {
	case agent.ChunkEvent:
		if m.session.AppendChunk(msg.paneIndex, msg.runID, ev.Text) {
			m.syncViewport(msg.paneIndex)
		}
		return m, waitForEvent(msg.paneIndex, msg.runID, msg.ch)

	case agent.DoneEvent:
		m.finishCancel(msg.paneIndex)
		synth := m.session.FinishPane(msg.paneIndex, msg.runID, ev.FullText, nil)
		m.syncViewport(msg.paneIndex)
		if synth != nil {
			cmd := m.startDispatch(*synth)
			m.syncViewport(synth.PaneIndex)
			return m, cmd
		}
		return m, nil

	case agent.ErrorEvent:
		m.finishCancel(msg.paneIndex)
		synth := m.session.FinishPane(msg.paneIndex, msg.runID, "", ev.Err)
		m.syncViewport(msg.paneIndex)
		if synth != nil {
			cmd := m.startDispatch(*synth)
			m.syncViewport(synth.PaneIndex)
			return m, cmd
		}
		return m, nil
	}
	return m, nil
}

func (m Model) handleCancelOrQuit() (tea.Model, tea.Cmd) {
	if m.session.AnyRunning() {
		m.cancelAllRuns()
		m.session.CancelAll()
		m.syncAllViewports()
		return m, nil
	}
	m.cancelAllRuns()
	return m, tea.Quit
}

func (m Model) handleGlobalKey(msg tea.KeyPressMsg) (bool, tea.Model, tea.Cmd) {
	if m.handleTargetKey(msg) {
		return true, m, nil
	}
	switch {
	case key.Matches(msg, m.keys.Quit):
		m.cancelAllRuns()
		return true, m, tea.Quit
	case key.Matches(msg, m.keys.NextFocus):
		m.cycleFocus(1)
		return true, m, nil
	case key.Matches(msg, m.keys.PrevFocus):
		m.cycleFocus(-1)
		return true, m, nil
	case key.Matches(msg, m.keys.ToggleMode):
		m.toggleMode()
		return true, m, nil
	case key.Matches(msg, m.keys.Synthesize):
		next, cmd := m.triggerSynthesis()
		return true, next, cmd
	case key.Matches(msg, m.keys.Help):
		m.help.ShowAll = !m.help.ShowAll
		m.layout()
		return true, m, nil
	}
	return false, m, nil
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, m.keys.Cancel) {
		return m.handleCancelOrQuit()
	}
	if m.editingModel {
		return m.handleModelEditKey(msg)
	}
	if m.isPromptInsertMode() {
		return m.handlePromptInsertKey(msg)
	}
	if handled, next, cmd := m.handleGlobalKey(msg); handled {
		return next, cmd
	}
	if m.focus == focusPrompt {
		return m.handlePromptNormalKey(msg)
	}
	return m.handlePaneKey(msg)
}

func (m Model) handleModelEditKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		if m.isPaneFocused() {
			m.session.SetPaneModel(m.focus, m.modelInput.Value())
		}
		m.editingModel = false
		m.modelInput.Blur()
		return m, nil
	case "esc":
		m.editingModel = false
		m.modelInput.Blur()
		return m, nil
	}
	var cmd tea.Cmd
	m.modelInput, cmd = m.modelInput.Update(msg)
	return m, cmd
}

func (m Model) handlePaneKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, m.keys.Insert) {
		m.focusPromptInInsert()
		return m, nil
	}
	if key.Matches(msg, m.keys.Zoom) {
		m.zoomed = !m.zoomed
		m.layout()
		m.syncAllViewports()
		return m, nil
	}
	if key.Matches(msg, m.keys.CycleAgent) {
		m.cyclePaneAgent()
		return m, nil
	}
	if key.Matches(msg, m.keys.EditModel) {
		m.openModelEditor()
		return m, nil
	}
	if key.Matches(msg, m.keys.CycleThinking) {
		if m.isPaneFocused() {
			m.session.CycleThinking(m.focus)
		}
		return m, nil
	}
	if m.isPaneFocused() {
		var cmd tea.Cmd
		m.viewports[m.focus], cmd = m.viewports[m.focus].Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) handlePromptInsertKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, m.keys.Submit) {
		return m.submitPrompt()
	}
	if idx, ok := altTargetKey(msg.String()); ok {
		m.session.ToggleTarget(idx)
		return m, nil
	}
	if msg.String() == "ctrl+s" {
		return m.triggerSynthesis()
	}
	var cmd tea.Cmd
	m.prompt, cmd = m.prompt.Update(msg)
	return m, cmd
}

func (m Model) handlePromptNormalKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.isNormalSubmitKey(msg) {
		return m.submitPrompt()
	}
	var cmd tea.Cmd
	m.prompt, cmd = m.prompt.Update(msg)
	return m, cmd
}

func (m *Model) handleTargetKey(msg tea.KeyPressMsg) bool {
	switch {
	case key.Matches(msg, m.keys.Target1):
		m.session.ToggleTarget(0)
		return true
	case key.Matches(msg, m.keys.Target2):
		m.session.ToggleTarget(1)
		return true
	case key.Matches(msg, m.keys.Target3):
		m.session.ToggleTarget(2)
		return true
	case key.Matches(msg, m.keys.SelectAll):
		m.session.SelectAllTargets()
		return true
	}
	return false
}

func (m Model) isNormalSubmitKey(msg tea.KeyPressMsg) bool {
	if key.Matches(msg, m.keys.Submit) {
		return true
	}
	return msg.String() == "enter"
}

func (m Model) isPaneFocused() bool {
	if m.focus < 0 {
		return false
	}
	return m.focus < len(m.viewports)
}

func (m Model) isPromptInsertMode() bool {
	if m.focus != focusPrompt {
		return false
	}
	return m.prompt.Mode() == vimarea.ModeInsert
}

func (m Model) isZoomedPane(visibleCount int) bool {
	if !m.zoomed {
		return false
	}
	if m.focus < 0 {
		return false
	}
	return m.focus < visibleCount
}

func (m *Model) layout() {
	headerHeight := 1
	footerHeight := 1
	if m.help.ShowAll {
		footerHeight = 4
	}
	promptBoxHeight := promptLines + 3 // 2 borders + 1 title line
	panesHeight := max(5, m.height-headerHeight-footerHeight-promptBoxHeight)
	m.panesHeight = panesHeight

	visible := m.session.VisiblePanes()
	zoomed := m.isZoomedPane(len(visible))
	count := len(visible)
	if zoomed {
		count = 1
	}

	paneOuterW := max(20, m.width/count)
	vpHeight := max(2, panesHeight-3) // 2 borders + 1 pane title row

	for i := range m.viewports {
		w := m.paneOuterWidth(i, len(visible), count, paneOuterW, zoomed)
		innerW := max(16, w-4) // 2 border + 2 horizontal padding
		m.paneContentW[i] = innerW
		m.viewports[i].SetWidth(innerW)
		m.viewports[i].SetHeight(vpHeight)
	}

	m.prompt.SetWidth(max(20, m.width-4))
	m.prompt.SetHeight(promptLines)
	m.help.SetWidth(m.width)
}

func (m *Model) openModelEditor() {
	if !m.isPaneFocused() {
		return
	}
	pane, ok := m.session.Pane(m.focus)
	if !ok {
		return
	}
	m.editingModel = true
	m.modelInput.SetValue(pane.Model)
	m.modelInput.CursorEnd()
	m.modelInput.Focus()
}

func (m Model) paneOuterWidth(idx, visibleCount, colCount, baseWidth int, zoomed bool) int {
	if zoomed {
		return baseWidth
	}
	if idx == visibleCount-1 {
		return max(20, m.width-baseWidth*(colCount-1))
	}
	return baseWidth
}

func (m Model) renderHeader() string {
	modeLabel := m.styles.ModeBadge.Render(strings.ToUpper(string(m.session.Mode())))
	visible := m.session.VisiblePanes()
	pills := make([]string, 0, len(visible))
	for i, pane := range visible {
		pills = append(pills, m.renderTargetPill(i+1, pane))
	}
	parts := append([]string{m.styles.Base.Title.Render("mim"), modeLabel}, pills...)
	return m.styles.Header.Width(m.width).Render(strings.Join(parts, " "))
}

func (m Model) renderModelEditor(border lipgloss.Style) string {
	label := "pane"
	if pane, ok := m.session.Pane(m.focus); ok {
		label = fmt.Sprintf("pane %d (%s)", pane.Index+1, pane.Label)
	}
	meta := fmt.Sprintf("Model for %s · enter apply · esc cancel (empty = default)", label)
	header := m.styles.PromptMeta.Render(meta)
	inner := lipgloss.JoinVertical(lipgloss.Left, header, m.modelInput.View())
	return border.Width(m.width).Height(promptLines+3).Padding(0, 1).Render(inner)
}

func (m Model) renderPane(pane *session.Pane, outerWidth int) string {
	focused := m.focus == pane.Index
	border := m.styles.PaneBorder
	titleStyle := m.styles.PaneTitle
	if focused {
		border = m.styles.PaneBorderFocused
		titleStyle = m.styles.PaneTitleFocused
	}

	roleTag := ""
	if pane.Role == session.RoleSynthesizer {
		roleTag = " · synth"
	}
	title := titleStyle.Render(fmt.Sprintf("%d: %s%s", pane.Index+1, pane.Label, roleTag))
	modelMeta := m.styles.Base.Subtle.Render("[" + pane.ModelSummary() + "]")
	status := m.renderStatus(pane.Status)
	header := lipgloss.NewStyle().MaxWidth(max(16, outerWidth-4)).MaxHeight(1).Render(title + " " + modelMeta + " " + status)

	content := lipgloss.JoinVertical(lipgloss.Left, header, m.viewports[pane.Index].View())
	return border.Width(outerWidth).Height(m.panesHeight).MaxHeight(m.panesHeight).Padding(0, 1).Render(content)
}

func (m Model) renderPanes() string {
	visible := m.session.VisiblePanes()
	if m.isZoomedPane(len(visible)) {
		return m.renderPane(visible[m.focus], m.width)
	}

	count := len(visible)
	baseW := max(20, m.width/count)
	rendered := make([]string, 0, count)
	for i, pane := range visible {
		w := baseW
		if i == count-1 {
			w = max(20, m.width-baseW*(count-1))
		}
		rendered = append(rendered, m.renderPane(pane, w))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, rendered...)
}

func (m Model) renderPrompt() string {
	if m.editingModel {
		return m.renderModelEditor(m.styles.PromptBorderFocused)
	}
	border := m.styles.PromptBorder
	if m.focus == focusPrompt {
		border = m.styles.PromptBorderFocused
	}

	targets := m.selectedTargetLabels()
	meta := fmt.Sprintf("Prompt [%s] · targets: %s · ctrl+enter send", m.prompt.Mode().String(), targets)
	header := m.styles.PromptMeta.Render(meta)
	inner := lipgloss.JoinVertical(lipgloss.Left, header, m.prompt.View())
	return border.Width(m.width).Padding(0, 1).Render(inner)
}

func (m Model) renderStatus(status session.Status) string {
	switch status {
	case session.StatusRunning:
		return m.styles.Base.Info.Render(m.spinner.View() + " running")
	case session.StatusDone:
		return m.styles.Base.Success.Render("done")
	case session.StatusError:
		return m.styles.Base.Error.Render("error")
	case session.StatusCanceled:
		return m.styles.Base.Warning.Render("canceled")
	default:
		return m.styles.Base.Muted.Render("idle")
	}
}

func (m Model) renderTargetPill(num int, pane *session.Pane) string {
	marker := "☐"
	style := m.styles.TargetUnselected
	if pane.Selected {
		marker = "✓"
		style = m.styles.TargetSelected
	}
	return style.Render(fmt.Sprintf("%d:%s %s", num, marker, pane.Label))
}

func (m Model) selectedTargetLabels() string {
	if !m.session.HasSubmitted() {
		return "both researchers"
	}
	selected := m.session.SelectedTargets()
	if len(selected) == 0 {
		return "none (press 1-3)"
	}
	labels := make([]string, 0, len(selected))
	for _, pane := range selected {
		labels = append(labels, pane.Label)
	}
	return strings.Join(labels, ", ")
}

func (m *Model) startDispatch(d session.Dispatch) tea.Cmd {
	if prev, ok := m.cancels[d.PaneIndex]; ok {
		prev()
	}
	runner := m.runners[d.PaneIndex]
	if runner == nil {
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	m.cancels[d.PaneIndex] = cancel

	ch := make(chan agent.Event, 32)
	go func() {
		defer close(ch)
		emit := func(ev agent.Event) {
			select {
			case ch <- ev:
			case <-ctx.Done():
			}
		}
		if err := runner.Run(ctx, d.Request, emit); err != nil {
			// CLI runner already emits ErrorEvent, but guard custom runners.
			_ = err
		}
	}()

	return waitForEvent(d.PaneIndex, d.RunID, ch)
}

func (m *Model) startDispatches(dispatches []session.Dispatch) []tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(dispatches))
	for _, d := range dispatches {
		cmds = append(cmds, m.startDispatch(d))
	}
	return cmds
}

func (m Model) submitPrompt() (tea.Model, tea.Cmd) {
	text := strings.TrimSpace(m.prompt.Value())
	if text == "" {
		return m, nil
	}
	dispatches := m.session.Submit(text)
	if len(dispatches) == 0 {
		return m, nil
	}
	m.prompt.Reset()
	cmds := m.startDispatches(dispatches)
	m.syncAllViewports()
	return m, tea.Batch(cmds...)
}

func (m *Model) syncAllViewports() {
	for i := range m.session.VisiblePanes() {
		m.syncViewport(i)
	}
}

func (m *Model) syncViewport(idx int) {
	pane, ok := m.session.Pane(idx)
	if !ok {
		return
	}
	atBottom := m.viewports[idx].AtBottom()
	md := pane.Markdown()
	var content string
	if md == "" {
		content = m.styles.Base.Muted.Render(emptyPaneHint(pane))
	} else {
		content = m.renderer.Render(fmt.Sprintf("pane-%d", idx), md, m.paneContentW[idx])
	}
	m.viewports[idx].SetContent(content)
	if atBottom {
		m.viewports[idx].GotoBottom()
	}
}

func (m *Model) toggleMode() {
	m.session.ToggleMode()
	visible := len(m.session.VisiblePanes())
	if m.focus >= visible {
		m.focus = visible - 1
	}
	m.layout()
	m.syncAllViewports()
}

func (m Model) triggerSynthesis() (tea.Model, tea.Cmd) {
	if m.session.Mode() != config.ModeSynthesize {
		m.session.SetMode(config.ModeSynthesize)
		m.layout()
	}
	dispatch, ok := m.session.TriggerSynthesis("")
	if !ok {
		return m, nil
	}
	cmds := m.startDispatches([]session.Dispatch{dispatch})
	m.syncAllViewports()
	return m, tea.Batch(cmds...)
}

// New constructs a TUI [Model] ready to run inside [tea.NewProgram].
func New(opts Options) Model {
	styles := NewStyles(opts.Theme)
	prompt := vimarea.New(
		vimarea.WithMode(vimarea.ModeInsert),
		vimarea.WithHeight(promptLines),
		vimarea.WithPlaceholder("Ask a research question... (ctrl+enter to send, esc for Normal mode)"),
		vimarea.WithStyles(styles.VimArea),
	)
	prompt.Focus()

	sp := spinner.New(spinner.WithSpinner(spinner.Dot))
	h := help.New()
	mi := textinput.New()
	mi.Placeholder = "model name (empty for CLI default)"

	var vps [3]viewport.Model
	for i := range vps {
		vp := viewport.New()
		vp.SoftWrap = true
		vp.FillHeight = true
		vps[i] = vp
	}

	m := Model{
		session:         opts.Session,
		runners:         opts.Runners,
		availableAgents: opts.AvailableAgents,
		styles:          styles,
		keys:            DefaultKeyMap(),
		renderer:        markdown.NewRenderer(opts.Theme),
		viewports:       vps,
		prompt:          prompt,
		modelInput:      mi,
		spinner:         sp,
		help:            h,
		cancels:         make(map[int]context.CancelFunc),
		focus:           focusPrompt,
		width:           120,
		height:          36,
		initialPrompt:   strings.TrimSpace(opts.InitialPrompt),
	}
	m.layout()
	return m
}

func waitForEvent(paneIndex int, runID uint64, ch <-chan agent.Event) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return agentStreamClosedMsg{paneIndex: paneIndex, runID: runID}
		}
		return agentEventMsg{
			paneIndex: paneIndex,
			runID:     runID,
			event:     ev,
			ch:        ch,
		}
	}
}

func emptyPaneHint(pane *session.Pane) string {
	if pane.Role == session.RoleSynthesizer {
		return "Synthesizer waits for both researchers, or press ctrl+s to synthesize."
	}
	return "Waiting for a prompt..."
}

func altTargetKey(keyStr string) (int, bool) {
	switch keyStr {
	case "alt+1":
		return 0, true
	case "alt+2":
		return 1, true
	case "alt+3":
		return 2, true
	default:
		return 0, false
	}
}
