// Package reading lays out what people read in the terminal: documents that an
// agent writes, text that a person typed, source code, and the page that shows
// them while they grow. It builds on Oolong and knows of no session or run.
package reading

import (
	"context"
	"fmt"
	"math"

	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/extensions/latex"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/kit"
)

// Look is how text reads on one terminal's own colors.
type Look struct {
	Theme  kit.Theme
	Syntax highlight.Renderer
	// Code is the ground of source blocks. It is empty in a terminal that
	// cannot show so small a step.
	Code grid.Style

	document markdown.Look
}

// flame is the color of the brand mark.
var flame = grid.RGBColor(251, 110, 48)

const codeGroundShare = 0.05

func NewLook(terminal program.Environment) (Look, error) {
	ground, depth := terminal.Ground(), terminal.Color()
	scheme := highlight.Scheme("github-dark")
	if ground.Light() {
		scheme = "github"
	}
	syntax, err := highlight.New(scheme)
	if err != nil {
		return Look{}, fmt.Errorf("terminal look: %w", err)
	}
	theme := kit.Suited(ground, terminal.Locale())
	if depth == grid.NoColor {
		theme.Selection = grid.Style{Attr: grid.Reverse}
	}
	theme.Accent.FG = flame
	if ground.Light() {
		theme.Accent.FG = grid.RGBColor(175, 62, 12)
		theme.Info.FG = theme.Info.FG.Blend(ground.FG, 0.2)
	}
	look := Look{Syntax: syntax}
	if ground.FG.Default() || ground.BG.Default() {
		theme.Subtle.FG = theme.Subtle.FG.Blend(theme.Text.FG, 0.25)
		theme.Muted.FG = theme.Muted.FG.Blend(theme.Text.FG, 0.35)
	} else {
		theme.Subtle.FG = neutralText(ground, subtleContrast, subtleShareLimit)
		theme.Muted.FG = neutralText(ground, mutedContrast, mutedShareLimit)
		if depth != grid.NoColor && depth != grid.Depth16 {
			look.Code.BG = ground.BG.Blend(ground.FG, codeGroundShare)
		}
	}
	theme.Context.FG = theme.Muted.FG
	// Text is written on the terminal's own background. A raised surface would
	// show only between the words of a dialog, so clear what it covers instead.
	theme.Surface = grid.Style{FG: theme.Muted.FG}
	look.Theme = theme
	look.document = look.markdown(terminal.Locale())
	return look, nil
}

// SearchedTheme makes the current match of a search stand out from the others.
// They have the band of a selection, and it would only get another text color.
func SearchedTheme(theme kit.Theme) kit.Theme {
	theme.Accent = theme.Selection.Merge(theme.Accent).Merge(grid.Style{Attr: grid.Bold | grid.Underline})
	return theme
}

// Quieter text is mixed from the terminal's own two colors until it has this
// contrast. One share for every terminal would read well on a dark background
// and vanish on a light one. Where the two colors are too close for that, the
// limits keep it apart from the text itself.
const (
	subtleContrast   = 3.7
	subtleShareLimit = 0.62
	mutedContrast    = 5.7
	mutedShareLimit  = 0.82
)

func neutralText(ground grid.Ground, contrast, limit float64) grid.Color {
	background := luminance(ground.BG.RGB())
	for share := 0.0; share < limit; share += 0.01 {
		color := ground.BG.Blend(ground.FG, share)
		text := luminance(color.RGB())
		if (max(text, background)+0.05)/(min(text, background)+0.05) >= contrast {
			return color
		}
	}
	return ground.BG.Blend(ground.FG, limit)
}

// luminance is the relative luminance of WCAG 2.
func luminance(color grid.RGB) float64 {
	linear := func(channel uint8) float64 {
		value := float64(channel) / 255
		if value <= 0.04045 {
			return value / 12.92
		}
		return math.Pow((value+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(color.R) + 0.7152*linear(color.G) + 0.0722*linear(color.B)
}

func (l Look) markdown(locale string) markdown.Look {
	theme := l.Theme
	heading := theme.Heading.Merge(theme.Info)
	document := markdown.Look{
		Text: theme.Text, Headings: []grid.Style{heading.Merge(grid.Style{Attr: grid.Underline}), heading, theme.Heading},
		Strong: theme.Strong, Emphasis: grid.Style{Attr: grid.Italic},
		Struck: theme.Muted, Code: theme.Info,
		Link: theme.Accent, Quote: theme.Text, Rail: theme.Divider,
		Marker: theme.Muted, Rule: theme.Divider,
		Glyphs: markdown.GlyphsFor(locale),
	}
	document.RenderCode = l.fence
	document.RenderMath = func(_ context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
		formula := latex.Render(source, latex.Look{Text: theme.Text, Rule: theme.Subtle, Error: theme.Danger, Glyphs: latex.GlyphsFor(locale)})
		return formula, formula.Err()
	}
	return document
}
