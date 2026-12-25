package terminal

import (
	"cmp"
	"path"
	"strings"
	"unicode"

	"github.com/Tangerg/oolong/ui/base"
)

func (d *agentDashboard) targetWorkspace() string {
	return cmp.Or(d.target.workspace, d.previewWorkspace)
}

func (d *agentDashboard) configureCompletion(a *app) {
	d.completion = newPromptCompletion(promptCompletionConfig{
		editor: &d.editor, keys: d.keys, names: a.names, commands: &d.commands,
		theme: a.sessions.theme, notices: d.notices,
		search:    func(query string) commandMatches { return d.commands.search(query, a, commandDetail) },
		detail:    func(name string) string { return d.commands.detail(name, a) },
		workspace: d.targetWorkspace,
		mention: func() (fileCompletion, error) {
			return fileCompletion{folder: fileFolder{workspace: d.targetWorkspace()}, hint: "reference", accept: d.insertReference}, nil
		},
	})
}

func (d *agentDashboard) insertReference(file string, token base.Token) error {
	editor := d.editor.Controller()
	value := file
	if path.Ext(path.Base(file)) == "" || strings.IndexFunc(file, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsNumber(r) && !strings.ContainsRune("._/-", r)
	}) >= 0 {
		value = "\"" + strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(file) + "\""
	}
	if token.EndsLine(editor) {
		value += " "
	}
	editor.Replace(token.Line, token.Start, token.End, value)
	return nil
}
