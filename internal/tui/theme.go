package tui

import (
	"image/color"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/nnutter/bobler/vimarea"
	"github.com/nnutter/designet"
)

// Styles holds Lip Gloss v2 styles for the mim TUI derived from a [designet.Theme].
type Styles struct {
	Base designet.Styles

	Header           lipgloss.Style
	ModeBadge        lipgloss.Style
	TargetSelected   lipgloss.Style
	TargetUnselected lipgloss.Style

	PaneBorder        lipgloss.Style
	PaneBorderFocused lipgloss.Style
	PaneTitle         lipgloss.Style
	PaneTitleFocused  lipgloss.Style

	PromptBorder        lipgloss.Style
	PromptBorderFocused lipgloss.Style
	PromptMeta          lipgloss.Style
	Footer              lipgloss.Style

	VimArea vimarea.Styles
}

// NewStyles builds TUI styles from a [designet.Theme].
func NewStyles(theme designet.Theme) Styles {
	base := theme.Styles()
	accentPrimary := colorOrNone(theme.Accent.Primary)
	accentSecondary := colorOrNone(theme.Accent.Secondary)
	borderDefault := colorOrNone(theme.Border.Default)
	borderFocused := colorOrNone(theme.Border.Focused)
	textPrimary := colorOrNone(theme.Text.Primary)
	textSecondary := colorOrNone(theme.Text.Secondary)
	textMuted := colorOrNone(theme.Text.Muted)
	textInverse := colorOrNone(theme.Text.Inverse)

	return Styles{
		Base:   base,
		Header: lipgloss.NewStyle().Padding(0, 1).Foreground(textPrimary),
		ModeBadge: lipgloss.NewStyle().
			Bold(true).
			Padding(0, 1).
			Foreground(textInverse).
			Background(accentPrimary),
		TargetSelected: lipgloss.NewStyle().
			Bold(true).
			Padding(0, 1).
			Foreground(textInverse).
			Background(accentSecondary),
		TargetUnselected: lipgloss.NewStyle().
			Padding(0, 1).
			Foreground(textMuted),

		PaneBorder: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderDefault),
		PaneBorderFocused: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderFocused),
		PaneTitle:        lipgloss.NewStyle().Bold(true).Foreground(textSecondary),
		PaneTitleFocused: lipgloss.NewStyle().Bold(true).Foreground(accentPrimary),

		PromptBorder: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderDefault),
		PromptBorderFocused: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderFocused),
		PromptMeta: lipgloss.NewStyle().Foreground(textMuted),
		Footer:     lipgloss.NewStyle().Padding(0, 1).Foreground(textMuted),

		VimArea: vimareaStyles(theme),
	}
}

func vimareaStyles(theme designet.Theme) vimarea.Styles {
	textPrimary := colorOrNone(theme.Text.Primary)
	textSecondary := colorOrNone(theme.Text.Secondary)
	textMuted := colorOrNone(theme.Text.Muted)
	accentPrimary := colorOrNone(theme.Accent.Primary)

	return vimarea.Styles{
		Focused: vimarea.StyleState{
			Base:             lipgloss.NewStyle(),
			Text:             lipgloss.NewStyle().Foreground(textPrimary),
			LineNumber:       lipgloss.NewStyle().Foreground(textMuted),
			CursorLineNumber: lipgloss.NewStyle().Foreground(accentPrimary).Bold(true),
			CursorLine:       lipgloss.NewStyle(),
			EndOfBuffer:      lipgloss.NewStyle().Foreground(textMuted),
			Placeholder:      lipgloss.NewStyle().Foreground(textMuted),
		},
		Blurred: vimarea.StyleState{
			Base:             lipgloss.NewStyle(),
			Text:             lipgloss.NewStyle().Foreground(textSecondary),
			LineNumber:       lipgloss.NewStyle().Foreground(textMuted),
			CursorLineNumber: lipgloss.NewStyle().Foreground(textMuted),
			CursorLine:       lipgloss.NewStyle(),
			EndOfBuffer:      lipgloss.NewStyle().Foreground(textMuted),
			Placeholder:      lipgloss.NewStyle().Foreground(textMuted),
		},
		Cursor: vimarea.CursorStyle{
			Color:        cursorColor(theme.Border.Focused),
			Blink:        false,
			NormalShape:  tea.CursorBlock,
			InsertShape:  tea.CursorBar,
			PendingShape: tea.CursorUnderline,
		},
	}
}

func colorOrNone(c color.Color) color.Color {
	if c == nil {
		return lipgloss.NoColor{}
	}
	return c
}

// cursorColor returns c only when it carries an explicit RGB color.
//
// OSC 12 (terminal cursor color) requires an RGB hex value and cannot reference
// the terminal's ANSI palette; passing lipgloss.NoColor or an ANSI/indexed
// color causes Bubble Tea to emit hardcoded VGA RGB (such as #000000 or
// #0000aa). Returning nil leaves the terminal's native cursor color intact.
func cursorColor(c color.Color) color.Color {
	switch c.(type) {
	case nil, lipgloss.NoColor, ansi.BasicColor, ansi.IndexedColor:
		return nil
	default:
		return c
	}
}
