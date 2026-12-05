// Package markdown renders agent Markdown output for terminal panes using
// Glamour v2 styled with a [designet.Theme].
package markdown

import (
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"

	"github.com/nnutter/designet"
	"github.com/nnutter/designet/designetglamour"
)

const minRenderWidth = 20

type cacheEntry struct {
	width    int
	source   string
	rendered string
}

func (e cacheEntry) matches(width int, source string) bool {
	if e.width != width {
		return false
	}
	return e.source == source
}

// Renderer renders Markdown strings with Glamour v2 using a [designet.Theme]
// and caches rendered output per pane key and width.
type Renderer struct {
	style     ansi.StyleConfig
	renderers map[int]*glamour.TermRenderer
	cache     map[string]cacheEntry
}

// NewRenderer creates a Markdown renderer styled from theme via designetglamour.
func NewRenderer(theme designet.Theme) *Renderer {
	style := designetglamour.StyleConfig(theme)
	// Pane borders already provide visual framing, so omit extra document margin.
	style.Document.Margin = new(uint(0))
	style.Document.BlockPrefix = ""
	style.Document.BlockSuffix = ""

	return &Renderer{
		style:     style,
		renderers: make(map[int]*glamour.TermRenderer),
		cache:     make(map[string]cacheEntry),
	}
}

// Render renders source Markdown for the given pane key at width columns.
//
// Results are cached by key, width, and source content so repeated TUI redraws
// do not re-parse unchanged Markdown.
func (r *Renderer) Render(key, source string, width int) string {
	if strings.TrimSpace(source) == "" {
		return ""
	}
	w := max(minRenderWidth, width)

	if entry, ok := r.cache[key]; ok {
		if entry.matches(w, source) {
			return entry.rendered
		}
	}

	rendered := r.renderUncached(source, w)
	r.cache[key] = cacheEntry{
		width:    w,
		source:   source,
		rendered: rendered,
	}
	return rendered
}

func (r *Renderer) renderUncached(source string, width int) string {
	tr, ok := r.renderers[width]
	if !ok {
		var err error
		tr, err = glamour.NewTermRenderer(
			glamour.WithStyles(r.style),
			glamour.WithWordWrap(width),
		)
		if err != nil {
			return source
		}
		r.renderers[width] = tr
	}

	out, err := tr.Render(source)
	if err != nil {
		return source
	}
	return strings.TrimRight(out, "\n")
}
