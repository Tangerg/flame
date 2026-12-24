package terminal

import (
	"context"
	"image"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/kit"
)

const fileCompletionPrefix = "@"

const commandDetailColumn = 23

// completionRows lists commands in columns and leaves the right-aligned
// metadata on file candidates.
type completionRows struct{ columnRows }

func newCompletionRows(glyphs kit.Glyphs, commands *commandCatalog) completionRows {
	return completionRows{columnRows{
		DefaultCompletionRenderer: base.DefaultCompletionRenderer{Marker: glyphs.Marker},
		column:                    commandDetailColumn,
		key: func(item base.Candidate) string {
			return commands.shortcut(strings.TrimPrefix(item.DisplayLabel(), commandPrefix))
		},
	}}
}

func (r completionRows) DrawRow(view grid.View, item base.Candidate, selected bool, look base.Look) {
	if strings.HasPrefix(item.DisplayLabel(), commandPrefix) {
		r.columnRows.DrawRow(view, item, selected, look)
		return
	}
	r.DefaultCompletionRenderer.DrawRow(view, item, selected, look)
}

type promptCompletion struct {
	promptCompletionConfig
	popup  *base.Completion
	panel  *kit.Panel
	prompt *promptView
}

type promptCompletionConfig struct {
	keys     *keymap.Map
	editor   *composerContent
	files    func() fileCompletion
	tasks    taskRunner
	commands *commandCatalog
	theme    kit.Theme
	glyphs   kit.Glyphs
	notify   func(string)
	search   func(query string) commandMatches
}

// The lookup captures its file root on the UI thread. Only the query runs
// in the background, never a lookup of the currently highlighted agent.
type fileCompletion struct {
	title, hint string
	search      func(context.Context, base.Token) ([]base.Candidate, error)
	accept      func(string, base.Token) error
}

func newPromptCompletion(cfg promptCompletionConfig) *promptCompletion {
	p := &promptCompletion{promptCompletionConfig: cfg}
	keys := base.DefaultCompletionKeys()
	keys.Bind(base.Accept, input.Chord{Code: input.Enter})
	p.popup = base.NewCompletion(base.CompletionConfig{
		Look: p.theme.Look(p.glyphs), Keys: keys, ClickAccept: true,
		Renderer:     newCompletionRows(p.glyphs, p.commands),
		CurrentToken: p.currentToken,
		Accept: func(candidate base.Candidate, token base.Token) {
			if token.Trigger.Prefix == fileCompletionPrefix {
				if err := p.files().accept(candidate.Text, token); err != nil {
					p.notify(err.Error())
				}
				return
			}
			editor := p.editor.Controller()
			value := candidate.Text
			if p.commands.arguments(value).TakesInput() && token.EndsLine(editor) {
				value += " "
			}
			editor.Replace(token.Line, token.Start, token.End, value)
		},
	})
	p.panel = kit.NewPanel(kit.PanelConfig{
		Scope: p.theme.Scope(), Content: p.popup.Element(), Box: kit.Box{Glyphs: p.glyphs, Padding: layout.Symmetric(0, 1), FooterAlign: layout.End},
		Title: func() string {
			if token, ok := p.popup.Token(); ok && token.Trigger.Prefix == fileCompletionPrefix {
				return p.files().title
			}
			return "commands"
		},
		Footer: p.footer,
	})
	return p
}

func (c *promptCompletion) lookup(request base.CompletionRequest, token base.Token) func() {
	if token.Trigger.Prefix == fileCompletionPrefix {
		files := c.files()
		return c.tasks.lookup(func(ctx context.Context) ([]base.Candidate, error) {
			return files.search(ctx, token)
		}, func(candidates []base.Candidate, err error) {
			if err != nil {
				if c.popup.Resolve(request, nil) {
					c.notify(err.Error())
				}
				return
			}
			c.popup.Resolve(request, candidates)
		})
	}
	found := c.search(token.Query)
	candidates := found.named
	if len(candidates) == 0 {
		candidates = found.worded
	}
	if len(candidates) == 0 {
		candidates = found.spelled
	}
	for i := range candidates {
		candidates[i] = candidates[i].WithPrefix(commandPrefix)
	}
	c.popup.Resolve(request, candidates)
	return nil
}

func (c *promptCompletion) currentToken() (base.Token, bool) {
	if !c.editor.Element().FocusedWithin() || c.prompt != nil && c.prompt.composer.recall != nil {
		return base.Token{}, false
	}
	editor := c.editor.Controller()
	token, ok := editor.TokenAtCursor(
		base.Trigger{Prefix: commandPrefix},
		base.Trigger{Prefix: fileCompletionPrefix},
	)
	if !ok || token.Trigger.Prefix != commandPrefix {
		return token, ok
	}
	if token.Line != 0 || c.prompt != nil && c.prompt.interrupts.parked() {
		return base.Token{}, false
	}
	prefix := editor.Session().Capture(0, token.PrefixStart())
	before := prefix.Project(func(_ base.ElementID, kind base.ElementKind, label string) string {
		if kind == fileElement {
			return ""
		}
		return label
	})
	return token, strings.TrimSpace(before) == ""
}

func (c *promptComposer) localFileCompletion() fileCompletion {
	return c.localFiles("workspace files", "attach", func(path string, token base.Token) error {
		return c.addAttachment(path, &token)
	})
}

func (c *composerContent) localFiles(title, hint string, accept func(string, base.Token) error) fileCompletion {
	resolver := c.attachments
	return fileCompletion{
		title: title, hint: hint, accept: accept,
		search: func(ctx context.Context, query base.Token) ([]base.Candidate, error) {
			if resolver == nil {
				return nil, nil
			}
			matches, err := resolver.Complete(ctx, query.Query)
			candidates := make([]base.Candidate, 0, len(matches))
			for _, match := range matches {
				candidates = append(candidates, completionCandidate(query, match.Path, match.Detail, match.Matched))
			}
			return candidates, err
		},
	}
}

// submit resolves the send key while suggestions are open and reports whether
// that is all it does. A command that needs nothing more is sent right away.
func (c *promptCompletion) submit() bool {
	runs, before := c.runsSelection(), c.editor.Controller().Text()
	if !c.popup.Submit(c.readyToRun()) {
		return false
	}
	return !runs || c.editor.Controller().Text() == before
}

func (c *promptCompletion) runsSelection() bool {
	token, open := c.popup.Token()
	selected, ok := c.popup.Current()
	return open && ok && token.Trigger.Prefix == commandPrefix && token.EndsLine(c.editor.Controller()) &&
		!c.commands.arguments(selected.Text).Required()
}

// readyToRun reports a command that is already spelled out, perhaps by an alias.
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
	return selected && candidate.Text == command.Name && !c.commands.arguments(command.Name).Required()
}

func (c *promptCompletion) area(available image.Rectangle) image.Rectangle {
	space := available.Size()
	frame := c.panel.Box().Overhead()
	if !c.popup.Open() || space.X <= frame.X || space.Y <= frame.Y {
		return image.Rectangle{}
	}
	// Match the composer's edges. A narrower panel leaves half a status line beside it.
	height := c.panel.HeightForWidth(space.X)
	return (layout.Placement{Anchor: layout.BottomLeft, Width: space.X, Height: height}).In(space).Add(available.Min)
}

func (c *promptCompletion) navigationKeys() string {
	var keys []string
	for _, action := range []keymap.Action{base.SelectPrev, base.SelectNext} {
		if key := firstKey(c.popup.Keys(), action, c.keys); key != "" {
			keys = append(keys, key)
		}
	}
	return strings.Join(keys, "/")
}

func (c *promptCompletion) acceptKey() string {
	if key := firstKey(c.keys, agentSwitch); key != "" {
		return key
	}
	if key := firstKey(c.popup.Keys(), base.Accept, c.keys); key != "" {
		return key
	}
	return firstKey(c.keys, sendPrompt)
}

func (c *promptCompletion) footer() string {
	if token, ok := c.popup.Token(); ok && token.Trigger.Prefix == fileCompletionPrefix {
		return c.acceptKey() + " " + c.files().hint
	}
	send := firstKey(c.keys, sendPrompt)
	if c.runsSelection() {
		return send + " run"
	}
	return send + " add arguments"
}

func completionCandidate(token base.Token, value, detail string, offsets []int) base.Candidate {
	return (base.Candidate{Text: value, Detail: detail, LabelMatches: offsets}).WithPrefix(token.Trigger.Prefix)
}
