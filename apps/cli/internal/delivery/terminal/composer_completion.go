package terminal

import (
	"context"
	"image"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const fileCompletionPrefix = "@"

const commandDetailColumn = 20

// candidateRow lists commands in columns and leaves the details of files at the
// right edge.
func (c *promptCompletion) candidateRow(view base.RowView, row base.Row[base.Candidate]) {
	painter := candidateRow{theme: c.theme, paths: true}
	if name, command := strings.CutPrefix(row.Item.DisplayLabel(), commandPrefix); command {
		painter.paths, painter.column, painter.aside = false, commandDetailColumn, text.Line{{Text: c.commands.shortcut(name)}}
		// A Run can start or end while the suggestions are open.
		if detail := c.detail(name); detail != row.Item.Detail {
			row.Item.Detail, row.Item.DetailMatches = detail, nil
		}
	}
	painter.paint(view, row)
}

// completedEditor is an editor with the suggestions for the text at its cursor.
type completedEditor struct {
	*kit.Editor
	popup *base.Completion
}

// promptCompletion suggests commands and files to the editors of one composer.
// Its panel shows the suggestions of the editor on screen.
type promptCompletion struct {
	promptCompletionConfig
	choices *keymap.Map
	panel   *kit.Panel
	prompt  *promptView
}

type promptCompletionConfig struct {
	keys     *keymap.Map
	editor   *composerContent
	files    func() fileCompletion
	tasks    taskRunner
	commands *commandCatalog
	theme    kit.Theme
	notices  notices
	search   func(query string) commandMatches
	detail   func(name string) string
}

// The lookup captures its file root on the UI thread. Only the query runs
// in the background, never a lookup of the currently highlighted agent.
type fileCompletion struct {
	title, hint string
	search      func(context.Context, base.Token) ([]base.Candidate, error)
	accept      func(string, base.Token) error
}

func newPromptCompletion(cfg promptCompletionConfig) *promptCompletion {
	c := &promptCompletion{promptCompletionConfig: cfg, choices: base.DefaultCompletionKeys()}
	c.choices.Bind(base.Accept, input.Chord{Code: input.Enter})
	c.panel = kit.NewPanel(kit.PanelConfig{
		Scope: quietFrame(c.theme).Scope(), Frame: kit.Frame{Padding: layout.Symmetric(0, 1)},
		Title: func() string {
			if token, ok := c.editor.popup.Token(); ok && token.Trigger.Prefix == fileCompletionPrefix {
				return " " + c.files().title + " "
			}
			return " Commands "
		},
	})
	return c
}

func (c *promptCompletion) equip(editor *kit.Editor) completedEditor {
	draft := editor.Controller()
	return completedEditor{Editor: editor, popup: base.NewCompletion(base.CompletionConfig{
		Look: c.theme.Look(), Keys: c.choices, ClickAccept: true, Editor: draft, Source: c.lookup,
		Row:          c.candidateRow,
		CurrentToken: func() (base.Token, bool) { return c.currentToken(draft) },
		Accept: func(candidate base.Candidate, token base.Token) {
			if token.Trigger.Prefix == fileCompletionPrefix {
				if err := c.files().accept(candidate.Text, token); err != nil {
					c.notices.warn(err.Error())
				}
				return
			}
			value := candidate.Text
			if c.commands.arguments(value).TakesInput() && token.EndsLine(draft) {
				value += " "
			}
			draft.Replace(token.Line, token.Start, token.End, value)
		},
	})}
}

// present shows the suggestions of the composer's current editor.
func (c *promptCompletion) present() { c.panel.SetContent(c.editor.popup.Element()) }

func (c *promptCompletion) lookup(ctx context.Context, token base.Token, deliver func([]base.Candidate)) {
	if token.Trigger.Prefix == fileCompletionPrefix {
		files := c.files()
		c.tasks.lookup(ctx, func(ctx context.Context) ([]base.Candidate, error) {
			return files.search(ctx, token)
		}, func(candidates []base.Candidate, err error) {
			if err != nil {
				candidates = nil
				warnFailed(c.notices, "search the files", err)
			}
			deliver(candidates)
		})
		return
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
	deliver(candidates)
}

func (c *promptCompletion) currentToken(editor *base.Editor) (base.Token, bool) {
	if c.prompt != nil && c.prompt.composer.recall != nil {
		return base.Token{}, false
	}
	token, ok := editor.TokenAtCursor(
		base.Trigger{Prefix: commandPrefix},
		base.Trigger{Prefix: fileCompletionPrefix},
	)
	if !ok || token.Trigger.Prefix != commandPrefix {
		return token, ok
	}
	if token.Line != 0 {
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
	if !c.editor.popup.Submit(c.readyToRun()) {
		return false
	}
	return !runs || c.editor.Controller().Text() == before
}

func (c *promptCompletion) runsSelection() bool {
	token, open := c.editor.popup.Token()
	selected, ok := c.editor.popup.Current()
	return open && ok && token.Trigger.Prefix == commandPrefix && token.EndsLine(c.editor.Controller()) &&
		!c.commands.arguments(selected.Text).Required()
}

// readyToRun reports a command that is already spelled out, perhaps by an alias.
func (c *promptCompletion) readyToRun() bool {
	token, open := c.editor.popup.Token()
	if !open || token.Trigger.Prefix != commandPrefix || token.Query == "" || token.Start+len(token.Query) != token.End {
		return false
	}
	command, found := c.commands.lookup(token.Query)
	if !found {
		return false
	}
	candidate, selected := c.editor.popup.Current()
	return selected && candidate.Text == command.Name && !c.commands.arguments(command.Name).Required()
}

func (c *promptCompletion) area(available image.Rectangle) image.Rectangle {
	space := available.Size()
	frame := kit.Box{Theme: c.theme, Frame: c.panel.Frame()}.Overhead()
	if !c.editor.popup.Open() || space.X <= frame.X || space.Y <= frame.Y {
		return image.Rectangle{}
	}
	// Match the composer's edges. A narrower panel leaves half a status line beside it.
	height := c.panel.HeightForWidth(space.X)
	return (layout.Placement{Anchor: layout.BottomLeft, Width: space.X, Height: height}).In(space).Add(available.Min)
}

func (c *promptCompletion) acceptKey() string {
	if key := firstKey(c.keys, agentSwitch); key != "" {
		return key
	}
	if key := firstKey(c.choices, base.Accept, c.keys); key != "" {
		return key
	}
	return firstKey(c.keys, sendPrompt)
}

// hint names the key that takes the current suggestion and what that does.
func (c *promptCompletion) hint() keyHint {
	if token, ok := c.editor.popup.Token(); ok && token.Trigger.Prefix == fileCompletionPrefix {
		return keyHint{key: c.acceptKey(), label: c.files().hint}
	}
	hint := keyHint{key: firstKey(c.keys, sendPrompt), label: "add arguments"}
	if c.runsSelection() {
		hint.label = "run"
	}
	return hint
}

func completionCandidate(token base.Token, value, detail string, offsets []int) base.Candidate {
	return (base.Candidate{Text: value, Detail: detail, LabelMatches: offsets}).WithPrefix(token.Trigger.Prefix)
}
