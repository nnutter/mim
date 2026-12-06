package tui

import "charm.land/bubbles/v2/key"

// KeyMap defines the keyboard bindings for the mim TUI.
type KeyMap struct {
	Submit        key.Binding
	NextFocus     key.Binding
	PrevFocus     key.Binding
	Target1       key.Binding
	Target2       key.Binding
	Target3       key.Binding
	SelectAll     key.Binding
	ToggleMode    key.Binding
	Synthesize    key.Binding
	CycleAgent    key.Binding
	EditModel     key.Binding
	CycleThinking key.Binding
	Zoom          key.Binding
	Insert        key.Binding
	Help          key.Binding
	Cancel        key.Binding
	Quit          key.Binding
}

// FullHelp returns the grouped keybindings shown when help is expanded.
func (k KeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Submit, k.Insert, k.NextFocus, k.PrevFocus},
		{k.Target1, k.Target2, k.Target3, k.SelectAll},
		{k.ToggleMode, k.Synthesize, k.CycleAgent, k.EditModel, k.CycleThinking, k.Zoom, k.Cancel, k.Quit},
	}
}

// ShortHelp returns the primary keybindings shown in the compact footer.
func (k KeyMap) ShortHelp() []key.Binding {
	return []key.Binding{
		k.Submit,
		k.NextFocus,
		k.Target1,
		k.ToggleMode,
		k.Synthesize,
		k.Help,
		k.Quit,
	}
}

// DefaultKeyMap returns the default keybindings for mim.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Submit: key.NewBinding(
			key.WithKeys("ctrl+enter", "alt+enter"),
			key.WithHelp("ctrl+enter", "send prompt"),
		),
		NextFocus: key.NewBinding(
			key.WithKeys("tab"),
			key.WithHelp("tab", "next pane"),
		),
		PrevFocus: key.NewBinding(
			key.WithKeys("shift+tab"),
			key.WithHelp("shift+tab", "prev pane"),
		),
		Target1: key.NewBinding(
			key.WithKeys("alt+1", "1"),
			key.WithHelp("1/alt+1", "toggle target 1"),
		),
		Target2: key.NewBinding(
			key.WithKeys("alt+2", "2"),
			key.WithHelp("2/alt+2", "toggle target 2"),
		),
		Target3: key.NewBinding(
			key.WithKeys("alt+3", "3"),
			key.WithHelp("3/alt+3", "toggle target 3"),
		),
		SelectAll: key.NewBinding(
			key.WithKeys("a"),
			key.WithHelp("a", "select all targets"),
		),
		ToggleMode: key.NewBinding(
			key.WithKeys("m"),
			key.WithHelp("m", "switch compare/synthesize"),
		),
		Synthesize: key.NewBinding(
			key.WithKeys("ctrl+s", "s"),
			key.WithHelp("ctrl+s", "synthesize"),
		),
		CycleAgent: key.NewBinding(
			key.WithKeys("c"),
			key.WithHelp("c", "cycle agent"),
		),
		EditModel: key.NewBinding(
			key.WithKeys("M"),
			key.WithHelp("M", "set model"),
		),
		CycleThinking: key.NewBinding(
			key.WithKeys("t"),
			key.WithHelp("t", "cycle thinking"),
		),
		Zoom: key.NewBinding(
			key.WithKeys("z"),
			key.WithHelp("z", "zoom pane"),
		),
		Insert: key.NewBinding(
			key.WithKeys("i"),
			key.WithHelp("i", "edit prompt"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Cancel: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "cancel/quit"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q"),
			key.WithHelp("q", "quit"),
		),
	}
}
