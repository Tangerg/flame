package terminal

import (
	"context"
	"image"
	"reflect"
	"strings"
	"unicode"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const fileCompletionPrefix = "@"

const commandDetailColumn = 21

// candidateRow lists commands in columns and leaves the details of files at the
// right edge.
func (c *promptCompletion) candidateRow(view base.RowView, row base.Row[base.Candidate]) {
	painter := control.CandidateRow{Theme: c.theme, Paths: true}
	if name, command := strings.CutPrefix(row.Item.DisplayLabel(), commandPrefix); command {
		painter.Paths, painter.Column, painter.Aside = false, commandDetailColumn, text.Line{{Text: c.commands.shortcut(name)}}
		if row.Selected {
			painter.Usage = c.commands.arguments(name).Usage()
		}
		// A Run can start or end while the suggestions are open.
		if detail := c.detail(name); detail != row.Item.Detail {
			row.Item.Detail, row.Item.DetailMatches = detail, nil
		}
	}
	painter.Paint(view, row)
}

// completedEditor is an editor with the suggestions for the text at its cursor.
type completedEditor struct {
	*kit.Editor
	popup *base.Completion
	view  *control.EditorView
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
	keys   *keymap.Map
	editor *composerContent
	names  *fileNames
	// workspace is where the draft is for, and mention what a file named in it
	// is for unless a command says so.
	workspace func() string
	mention   func() (fileCompletion, error)
	commands  *commandCatalog
	theme     kit.Theme
	notices   control.Notices
	search    func(query string) commandMatches
	detail    func(name string) string
}

// completionRows is how many files are offered at once. People go on typing
// rather than look through more.
const completionRows = 50

// fileCompletion says what comes of a file that is chosen after @.
type fileCompletion struct {
	folder fileFolder
	hint   string
	accept func(string, base.Token) error
}

// findingFiles stands beside the keys until there is something to choose.
var findingFiles = control.Hint{Label: "finding files"}

func newPromptCompletion(cfg promptCompletionConfig) *promptCompletion {
	c := &promptCompletion{promptCompletionConfig: cfg, choices: base.DefaultCompletionKeys()}
	c.choices.Bind(base.Accept, input.Chord{Code: input.Enter})
	c.panel = kit.NewPanel(kit.PanelConfig{
		Scope: control.QuietFrame(c.theme).Scope(), Frame: kit.Frame{Border: topRule, Padding: layout.Symmetric(0, 1)},
		Title: func() string {
			if token, ok := c.editor.popup.Token(); ok && token.Trigger.Prefix == fileCompletionPrefix {
				return " " + c.filesTitle() + " "
			}
			return " Commands "
		},
	})
	return c
}

func (c *promptCompletion) equip(editor *kit.Editor) completedEditor {
	draft := editor.Controller()
	popup := base.NewCompletion(base.CompletionConfig{
		Look: c.theme.Look(), Keys: c.choices, ClickAccept: true, Editor: draft, Source: c.lookup,
		Row:          c.candidateRow,
		CurrentToken: func() (base.Token, bool) { return c.currentToken(editor) },
		Accept: func(candidate base.Candidate, token base.Token) {
			if token.Trigger.Prefix == fileCompletionPrefix {
				files, err := c.files()
				if err == nil {
					err = files.accept(candidate.Text, token)
				}
				if err != nil {
					c.notices.Warn(err.Error())
				}
				return
			}
			value := candidate.Text
			if c.commands.arguments(value).TakesInput() && token.EndsLine(draft) {
				value += " "
			}
			draft.Replace(token.Line, token.Start, token.End, value)
		},
	})
	return completedEditor{Editor: editor, popup: popup, view: &control.EditorView{}}
}

// present shows the suggestions of the composer's current editor.
func (c *promptCompletion) present() { c.panel.SetContent(c.editor.popup.Element()) }

func (c *promptCompletion) lookup(_ context.Context, token base.Token, deliver func([]base.Candidate)) {
	if token.Trigger.Prefix == fileCompletionPrefix {
		c.lookupFiles(token, deliver)
		return
	}
	deliver(c.commandCandidates(token.Query))
}

func (c *promptCompletion) commandCandidates(query string) []base.Candidate {
	found := c.search(query)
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
	return candidates
}

// replaceCommands asks for the suggestions again only if they come out
// different: a new offer takes no key before the next frame shows it.
func (c *promptCompletion) replaceCommands(replace func()) {
	token, asked := c.editor.popup.CurrentToken()
	if !asked || token.Trigger.Prefix != commandPrefix {
		replace()
		return
	}
	offered := c.commandCandidates(token.Query)
	replace()
	if !reflect.DeepEqual(offered, c.commandCandidates(token.Query)) {
		c.editor.popup.Refresh()
	}
}

func (c *promptCompletion) currentToken(editor *kit.Editor) (base.Token, bool) {
	// Restoring a draft can move the cursor before the editor takes over
	// the composer. Only the active editor owns its completion callbacks.
	if c.editor.Editor != editor || c.prompt != nil && c.prompt.composer.recall != nil {
		return base.Token{}, false
	}
	draft := editor.Controller()
	token, ok := draft.TokenAtCursor(
		base.Trigger{Prefix: commandPrefix},
		base.Trigger{Prefix: fileCompletionPrefix},
	)
	if !ok || token.Trigger.Prefix != commandPrefix {
		return token, ok
	}
	if token.Line != 0 {
		return base.Token{}, false
	}
	before, _ := draft.Session().Capture(0, token.PrefixStart()).Split()
	return token, strings.TrimSpace(before) == ""
}

func (c *promptCompletion) lookupFiles(token base.Token, deliver func([]base.Candidate)) {
	files, err := c.files()
	if err != nil || files.folder == (fileFolder{}) {
		deliver(nil)
		if err != nil {
			c.notices.Warn(err.Error())
		}
		return
	}
	known := c.names.search(files.folder, c.editor.popup.Refresh)
	if known == nil {
		return
	}
	found := rankFiles(known.files, token.Query)
	candidates := make([]base.Candidate, 0, completionRows)
	for _, file := range found[:min(len(found), completionRows)] {
		candidates = append(candidates, base.Candidate{Text: file.path, LabelMatches: file.matched(token.Query)})
	}
	deliver(candidates)
	switch limit := known.limit(); {
	case known.err != nil:
		warnFailed(c.notices, "list the files", known.err)
	case len(candidates) == 0 && limit != "":
		c.notices.Tell("no matches in " + limit)
	}
}

func (c *promptCompletion) files() (fileCompletion, error) {
	command, _, _ := c.editor.slashCommand()
	switch command {
	case "attach":
		folder, err := c.editor.local.folder()
		return fileCompletion{folder: folder, hint: "path", accept: c.insertPath}, err
	case "read", "diff":
		return fileCompletion{folder: fileFolder{workspace: c.workspace()}, hint: "path", accept: c.insertPath}, nil
	default:
		return c.mention()
	}
}

func (c *promptCompletion) insertPath(file string, token base.Token) error {
	c.editor.Controller().Replace(token.Line, token.PrefixStart(), token.End, file)
	return nil
}

// Show the expected argument until the user starts typing it.
func (c *promptCompletion) drawUsage(frame scene.Frame) {
	editor := c.editor.Controller()
	if !editor.Element().Focused() || c.editor.popup.Open() {
		return
	}
	typed := editor.Text()
	name, argument, ok := c.editor.slashCommand()
	if !ok || strings.TrimSpace(argument) != "" || strings.Contains(typed, "\n") {
		return
	}
	usage := c.commands.arguments(name).Usage()
	at := text.Width(typed)
	if strings.TrimRightFunc(typed, unicode.IsSpace) == typed {
		at++
	}
	text.Of(usage, c.theme.Subtle).Truncate(max(frame.Bounds().Dx()-at, 0), c.theme.Glyphs.Ellipsis).Draw(frame.View, at, 0)
}

// filesTitle names the folder unless it is the workspace of the draft.
func (c *promptCompletion) filesTitle() string {
	files, err := c.files()
	if err != nil || files.folder == (fileFolder{workspace: c.workspace()}) {
		return "Files"
	}
	return "Files in " + files.folder.name()
}

func (c *promptComposer) attachMention() (fileCompletion, error) {
	folder, err := c.local.folder()
	return fileCompletion{folder: folder, hint: "attach", accept: func(path string, token base.Token) error {
		item, err := c.resolveAttachment(path)
		if err != nil {
			return err
		}
		c.Controller().ReplaceElement(token.Line, token.PrefixStart(), token.End, fileSpec(item, true))
		c.flash(attachmentNotice(item))
		return nil
	}}, err
}

// A late click on a replacement must not become an ordinary newline.
const replaceSelection keymap.Action = "replace-selection-with-newline"

func (e completedEditor) editSelection(action keymap.Action) bool {
	editor := e.Controller()
	if _, _, selected := editor.Selection(); !selected {
		return false
	}
	switch action {
	case base.Dismiss:
		editor.SelectNone()
		return true
	case replaceSelection:
		return editor.Do(base.InsertNewline)
	case base.Copy:
		return editor.Do(base.Copy)
	}
	return false
}

// Both composers edit the selection before considering a completion or a send.
func (c *promptCompletion) submit(action keymap.Action) bool {
	if c.editor.editSelection(replaceSelection) {
		return true
	}
	popup := c.editor.popup
	// Steering may accept a candidate for review, but never runs a
	// suggested command.
	if action == steerPrompt {
		return popup.Submit(false)
	}
	token, _ := popup.Token()
	selected, _, run := c.commandSelection(token)
	if !run {
		return popup.Submit(false)
	}
	// An exact command or alias needs no suggestion to run.
	if command, found := c.commands.lookup(token.Query); found && command.Name == selected.Text {
		return popup.Submit(true)
	}
	// Oolong consumes the key without inserting a candidate that has not
	// been shown yet. Never run the partial command in that case.
	before := c.editor.Controller().Text()
	return popup.Submit(false) && c.editor.Controller().Text() == before
}

// Editing a command name must leave any text after the caret for review.
// The end of the command's line may still precede the rest of the draft.
func (c *promptCompletion) commandSelection(token base.Token) (selected base.Candidate, verb string, run bool) {
	selected, ok := c.editor.popup.Current()
	editor := c.editor.Controller()
	if !ok || token.Trigger.Prefix != commandPrefix || editor.Cursor().Compare(control.TextEnd(editor.Text())) != 0 {
		return selected, "complete", false
	}
	switch {
	case c.commands.arguments(selected.Text).Required():
		return selected, "add arguments", false
	case !c.commands.forAgent(selected.Text):
		return selected, "run", true
	case selected.Text == token.Query:
		return selected, "send", true
	default:
		return selected, "complete", false
	}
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
	if key := control.FirstKey(c.keys, agentSwitch); key != "" {
		return key
	}
	if key := control.FirstKey(c.choices, base.Accept, c.keys); key != "" {
		return key
	}
	return control.FirstKey(c.keys, sendPrompt)
}

// Only distinguish completion from submission when the keys do different things.
func (c *promptCompletion) hints() []control.Hint {
	token, _ := c.editor.popup.Token()
	if token.Trigger.Prefix == fileCompletionPrefix {
		files, _ := c.files()
		return []control.Hint{{Key: c.acceptKey(), Label: files.hint}}
	}
	selected, verb, run := c.commandSelection(token)
	send := control.FirstKey(c.keys, sendPrompt)
	hints := []control.Hint{{Key: send, Label: verb}}
	if !run {
		return hints
	}
	if key := c.acceptKey(); key != send && (selected.Text != token.Query || c.commands.arguments(selected.Text).TakesInput()) {
		hints = append(hints, control.Hint{Key: key, Label: "complete"})
	}
	return hints
}
