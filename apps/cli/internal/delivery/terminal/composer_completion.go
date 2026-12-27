package terminal

import (
	"context"
	"image"
	"reflect"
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
	keys   *keymap.Map
	editor *composerContent
	names  *fileNames
	// workspace is where the draft is for, and mention what a file named in it
	// is for unless a command says so.
	workspace func() string
	mention   func() (fileCompletion, error)
	commands  *commandCatalog
	theme     kit.Theme
	notices   notices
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
var findingFiles = keyHint{label: "finding files"}

func newPromptCompletion(cfg promptCompletionConfig) *promptCompletion {
	c := &promptCompletion{promptCompletionConfig: cfg, choices: base.DefaultCompletionKeys()}
	c.choices.Bind(base.Accept, input.Chord{Code: input.Enter})
	c.panel = kit.NewPanel(kit.PanelConfig{
		Scope: quietFrame(c.theme).Scope(), Frame: kit.Frame{Padding: layout.Symmetric(0, 1)},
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
	return completedEditor{Editor: editor, popup: base.NewCompletion(base.CompletionConfig{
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
	prefix := draft.Session().Capture(0, token.PrefixStart())
	before := prefix.Project(func(_ base.ElementID, kind base.ElementKind, label string) string {
		if kind == fileElement {
			return ""
		}
		return label
	})
	return token, strings.TrimSpace(before) == ""
}

func (c *promptCompletion) lookupFiles(token base.Token, deliver func([]base.Candidate)) {
	files, err := c.files()
	if err != nil || files.folder == (fileFolder{}) {
		deliver(nil)
		if err != nil {
			c.notices.warn(err.Error())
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
		c.notices.tell("no matches in " + limit)
	}
}

func (c *promptCompletion) files() (fileCompletion, error) {
	command, _, _ := parseSlashCommand(c.editor.Controller().Text())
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
		return c.addAttachment(path, &token)
	}}, err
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
		files, _ := c.files()
		return keyHint{key: c.acceptKey(), label: files.hint}
	}
	hint := keyHint{key: firstKey(c.keys, sendPrompt), label: "add arguments"}
	if c.runsSelection() {
		hint.label = "run"
	}
	return hint
}
