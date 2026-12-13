package terminal

import (
	"cmp"
	"context"
	"path"
	"strings"
	"unicode"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
)

func (d *agentDashboard) targetWorkspace() string {
	return cmp.Or(d.target.workspace, d.previewWorkspace)
}

func (d *agentDashboard) configureCompletion(a *app) {
	d.completion = newPromptCompletion(promptCompletionConfig{
		editor: &d.editor, tasks: a.tasks, slot: latestSlot(), commands: &d.commands,
		theme: a.sessions.theme, glyphs: a.sessions.glyphs, notify: d.notice,
		availability: func(name string) extensions.CommandAvailability { return d.commands.availability(name, a) },
		files:        func() fileCompletion { return d.fileCompletion(a.runtime) },
	})
	d.editor.Controller().Session().Subscribe(func(base.ChangeMap) { d.completion.refreshCompletion() })
}

func (d *agentDashboard) fileCompletion(runtime Workspaces) fileCompletion {
	root := d.targetWorkspace()
	files := fileCompletion{
		title: "files · " + workspaceName(root), hint: "tab reference", accept: d.insertReference,
		search: func(ctx context.Context, query base.Token) ([]base.Candidate, error) {
			if root == "" {
				return nil, nil
			}
			paths, err := runtime.FileSuggestions(ctx, root, query.Query)
			if err != nil {
				return nil, err
			}
			var candidates []base.Candidate
			for _, file := range paths {
				if strings.IndexFunc(file, unicode.IsControl) < 0 {
					candidates = append(candidates, completionCandidate(query, file, "", nil))
				}
			}
			return candidates, nil
		},
	}
	message, err := d.editor.message()
	if err != nil {
		files.search = func(context.Context, base.Token) ([]base.Candidate, error) { return nil, err }
		return files
	}
	name, _, _ := parseSlashCommand(message.Text)
	switch name {
	case "attach":
		return d.editor.localFiles("local files", "tab path", d.insertPath)
	case "read", "preview", "diff":
		files.hint, files.accept = "tab path", d.insertPath
	}
	return files
}

func (d *agentDashboard) insertPath(file string, token base.Token) error {
	d.editor.Controller().Replace(token.Line, token.Start-len(token.Trigger.Prefix), token.End, file)
	return nil
}

func (d *agentDashboard) insertReference(file string, token base.Token) error {
	editor := d.editor.Controller()
	value := file
	if path.Ext(path.Base(file)) == "" || strings.IndexFunc(file, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsNumber(r) && !strings.ContainsRune("._/-", r)
	}) >= 0 {
		value = "\"" + strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(file) + "\""
	}
	if token.End == len(strings.Split(editor.Text(), "\n")[token.Line]) {
		value += " "
	}
	editor.Replace(token.Line, token.Start, token.End, value)
	return nil
}

func (d *agentDashboard) handleCompletion(key input.Key, send bool) bool {
	c := d.completion
	if send && c.handleSend() {
		return true
	}
	if c.tasks.operations.Active(c.slot) {
		if key.Is(input.Esc, 0) {
			c.dismiss()
			return true
		}
		if send || key.Is(input.Tab, 0) {
			return true
		}
	}
	return c.handleCompletion(key)
}
