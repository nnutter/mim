package markdown_test

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/nnutter/designet"

	"github.com/nnutter/mim/internal/markdown"
)

func TestRendererRendersMarkdownAndCaches(t *testing.T) {
	r := markdown.NewRenderer(designet.CatppuccinMocha())

	src := "# Findings\n\n- First point\n- Second point\n\n```go\nfmt.Println(\"hi\")\n```\n"
	first := r.Render("pane-0", src, 60)
	plain := ansi.Strip(first)
	assert.Contains(t, plain, "Findings")
	assert.Contains(t, plain, "First point")
	assert.Contains(t, plain, "Println")

	second := r.Render("pane-0", src, 60)
	assert.Equal(t, first, second)

	narrow := r.Render("pane-0", src, 24)
	assert.Contains(t, ansi.Strip(narrow), "Findings")
}

func TestRendererEmptySourceReturnsEmpty(t *testing.T) {
	r := markdown.NewRenderer(designet.ANSI())
	assert.Empty(t, r.Render("pane-0", "   \n", 80))
}

func TestRendererWithoutColorEmitsPlainText(t *testing.T) {
	r := markdown.NewRenderer(designet.CatppuccinMocha().WithoutColor())
	out := r.Render("pane-0", "# Heading\n\nPlain body text.", 80)
	plain := ansi.Strip(out)
	assert.Contains(t, plain, "Heading")
	assert.Contains(t, plain, "Plain body text.")
}
