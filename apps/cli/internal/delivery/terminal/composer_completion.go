package terminal

import (
	"context"
	"image"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
)

const attachmentCompletionPrefix = "@"

type completionGate struct {
	suppressed *base.Token
}

func (c *completionGate) Allow(query base.Token) bool {
	if c.suppressed == nil {
		return true
	}
	if *c.suppressed == query {
		return false
	}
	c.Reset()
	return true
}

func (c *completionGate) Suppress(query base.Token) {
	c.suppressed = &query
}

func (c *completionGate) Reset() {
	c.suppressed = nil
}

type promptCompletion struct {
	popup    *base.Completion
	group    *scene.Group
	gate     completionGate
	composer *promptComposer
	tasks    taskRunner
	commands *commandCatalog
	prompt   *promptView
	theme    kit.Theme
	glyphs   kit.Glyphs

	notify       func(string)
	availability func(name string) extensions.CommandAvailability
}

type promptCompletionConfig struct {
	composer     *promptComposer
	tasks        taskRunner
	commands     *commandCatalog
	theme        kit.Theme
	glyphs       kit.Glyphs
	notify       func(string)
	availability func(name string) extensions.CommandAvailability
}

func newPromptCompletion(cfg promptCompletionConfig) *promptCompletion {
	p := &promptCompletion{
		composer: cfg.composer, tasks: cfg.tasks, commands: cfg.commands, theme: cfg.theme, glyphs: cfg.glyphs,
		notify: cfg.notify, availability: cfg.availability,
	}
	keys := base.DefaultCompletionKeys()
	keys.Bind(base.Accept, input.Chord{Code: input.Enter})
	p.popup = base.NewCompletion(base.CompletionConfig{
		Look: p.theme.Look(p.glyphs), Keys: keys,
		Renderer:     completionRows{marker: p.glyphs.Marker},
		CurrentToken: p.currentToken,
		Accept: func(candidate base.Candidate, token base.Token) {
			// Acceptance closes both halves of completion: Oolong has already
			// dismissed the list, while the application must retire its async
			// producer so an older file lookup cannot reopen the accepted token.
			p.tasks.operations.Cancel(completionOperation)
			if token.Trigger.Prefix == attachmentCompletionPrefix {
				p.acceptAttachmentCompletion(candidate.Text, token)
				return
			}
			p.gate.Reset()
			editor := p.composer.Controller()
			value := candidate.Text
			if p.commands.arguments(value).TakesInput() && token.End == len(editor.Text()) {
				value += " "
			}
			editor.Replace(token.Line, token.Start, token.End, value)
			if query, ok := p.currentToken(); ok {
				p.gate.Suppress(query)
				p.popup.Dismiss()
			}
		},
	})
	return p
}

func (c *promptCompletion) refreshCompletion() {
	c.tasks.operations.Cancel(completionOperation)
	token, ok := c.currentToken()
	if !ok {
		c.gate.Reset()
		c.popup.Dismiss()
		return
	}
	if !c.gate.Allow(token) {
		c.popup.Dismiss()
		return
	}
	if token.Trigger.Prefix == attachmentCompletionPrefix {
		c.completeFiles(token)
		return
	}
	found := c.commands.find(token.Query)
	candidates := make([]base.Candidate, 0, len(found))
	for _, match := range found {
		availability := c.availability(match.Command.Name)
		detail := match.Command.Title
		if !availability.Enabled() {
			detail = "unavailable: " + availability.Reason()
		}
		candidates = append(candidates, completionCandidate(token, match.Command.Name, detail, match.At))
	}
	c.popup.Offer(token, candidates)
}

func (c *promptCompletion) currentToken() (base.Token, bool) {
	if c.composer.recall.offset > 0 || !c.composer.Editor.Element().FocusedWithin() {
		return base.Token{}, false
	}
	token, ok := c.composer.Controller().TokenAtCursor(
		base.Trigger{Prefix: commandPrefix, AtStart: true},
		base.Trigger{Prefix: attachmentCompletionPrefix},
	)
	return token, ok && (token.Trigger.Prefix != commandPrefix || token.Line == 0)
}

func (c *promptCompletion) handleCompletion(event input.Event) bool {
	_, wasOpen := c.popup.Token()
	handled := c.popup.Handle(event)
	if !handled || !wasOpen || c.popup.Open() {
		return handled
	}
	if query, ok := c.currentToken(); ok {
		c.gate.Suppress(query)
	} else {
		c.gate.Reset()
	}
	return true
}

func (c *promptCompletion) completeFiles(query base.Token) {
	if !c.popup.Dismiss() {
		return
	}
	if c.composer.attachments == nil {
		return
	}
	resolver := c.composer.attachments
	c.tasks.session(completionOperation,
		func(ctx context.Context) ([]base.Candidate, error) {
			matches, err := resolver.Complete(ctx, query.Query)
			candidates := make([]base.Candidate, 0, len(matches))
			for _, match := range matches {
				candidates = append(candidates, completionCandidate(query, match.Path, match.Detail, match.Matched))
			}
			return candidates, err
		},
		func(candidates []base.Candidate, err error) {
			if !c.gate.Allow(query) {
				c.popup.Dismiss()
				return
			}
			if err != nil {
				c.popup.Dismiss()
				c.notify(err.Error())
				return
			}
			c.popup.Offer(query, candidates)
		},
	)
}

func (c *promptCompletion) readyToRun() bool {
	token, open := c.popup.Token()
	if !open || token.Trigger.Prefix != commandPrefix || token.Query == "" || token.Start+len(token.Query) != token.End {
		return false
	}
	command, found := c.commands.lookup(token.Query)
	if !found {
		return false
	}
	candidate, selected := c.popup.Current()
	return selected && candidate.Text == command.Name && c.commands.arguments(command.Name) != extensions.RequiredArguments
}

func (c *promptCompletion) Element() scene.Element {
	if c.group == nil {
		c.group = scene.NewGroup(scene.GroupConfig{
			Items: []scene.Item{{Element: c.popup.Element(), Size: layout.Flex(1)}},
			Element: scene.ElementConfig{Enabled: c.popup.Open, Paint: func(frame scene.Frame) {
				box, area := c.placement(frame.Bounds().Size())
				box.Draw(frame.View.Sub(area))
			}},
			Layout: func(space image.Point, _ []scene.Item) []image.Rectangle {
				box, area := c.placement(space)
				return []image.Rectangle{box.InnerRect(area.Size()).Add(area.Min)}
			},
		})
	}
	return c.group.Element()
}

func (c *promptCompletion) placement(space image.Point) (kit.Box, image.Rectangle) {
	width, height := space.X, space.Y
	rows := c.popup.HeightForWidth(width)
	promptHeight := c.prompt.HeightForWidth(width)
	if densityForShell(width, height).usesMinimalPrompt() {
		promptHeight = 1
	}
	availableHeight := height - promptHeight
	if width <= 4 || availableHeight <= 2 || rows <= 0 {
		return kit.Box{}, image.Rectangle{}
	}
	send := firstKey(c.prompt.keys, sendPrompt)
	title, footer := "commands", "tab complete"
	if token, ok := c.popup.Token(); ok && token.Trigger.Prefix == attachmentCompletionPrefix {
		title, footer = "workspace files", "tab attach"
	} else if c.readyToRun() {
		footer = send + " run"
	} else if selected, ok := c.popup.Current(); ok && c.commands.arguments(selected.Text) == extensions.RequiredArguments {
		footer = send + " add arguments"
	}
	box := kit.Box{Theme: c.theme, Glyphs: c.glyphs, Padding: layout.Symmetric(0, 1), Title: title, Footer: footer, FooterAlign: layout.End}
	area := (layout.Placement{Anchor: layout.BottomLeft, Height: rows + box.Overhead().Y}).In(image.Pt(width, availableHeight))
	return box, area
}

func completionCandidate(token base.Token, value, detail string, offsets []int) base.Candidate {
	prefix := token.Trigger.Prefix
	matched := make([]int, len(offsets))
	for index, offset := range offsets {
		matched[index] = len(prefix) + offset
	}
	return base.Candidate{Text: value, Label: prefix + value, Detail: detail, Matched: matched}
}

type completionRows struct{ marker string }

func (r completionRows) Width(candidate base.Candidate) int {
	return text.Width(r.marker) + 1 + base.DefaultCompletionRenderer{}.Width(candidate)
}

func (r completionRows) DrawRow(view grid.View, candidate base.Candidate, selected bool, look base.Look) {
	width, _ := view.Size()
	style := look.Text
	if selected {
		style = style.Merge(look.Selection)
		view.Fill(view.Bounds(), style)
		view.Text(0, 0, r.marker, style.Merge(look.Accent))
	}
	x := text.Width(r.marker) + 1
	accent := style.Merge(look.Accent)
	label := text.Highlight(candidate.Label, candidate.Matched, style, accent)
	x += label.Truncate(width-x, look.Ellipsis).Draw(view, x, 0)
	detailX := max(x+2, min(25, width/2))
	if detailX < width {
		text.Of(candidate.Detail, style.Merge(look.Subtle)).Truncate(width-detailX, look.Ellipsis).Draw(view, detailX, 0)
	}
}
