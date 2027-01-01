package terminal

import (
	"context"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/text"
)

// changeChoice is one changed file, or all of them together.
type changeChoice []workspace.FileDiff

func changedFiles(changes []workspace.Change) []workspace.FileDiff {
	files := make([]workspace.FileDiff, len(changes))
	for i, change := range changes {
		files[i].Change = change
	}
	slices.SortFunc(files, func(a, b workspace.FileDiff) int { return strings.Compare(a.Path, b.Path) })
	return files
}

func changeChoices(files []workspace.FileDiff) []changeChoice {
	var choices []changeChoice
	if len(files) > 1 {
		choices = append(choices, files)
	}
	for i := range files {
		choices = append(choices, files[i:i+1])
	}
	return choices
}

func (c changeChoice) path() string {
	if len(c) > 1 {
		return ""
	}
	return c[0].Path
}

func (w *workspaceScreens) buildChangeList() {
	w.changes = control.NewPickerDialog(control.PickerDialogConfig[changeChoice]{
		Stack: w.stack, Title: "Workspace changes", Verb: control.Always[changeChoice]("read diff"), Stays: true, Dismissed: w.forgetChoice,
		PickerConfig: control.PickerConfig[changeChoice]{
			Placeholder: "search changed files", Paths: true,
			Key: changeChoice.path,
			Label: func(files changeChoice) string {
				if len(files) > 1 {
					return "All " + countedNoun(len(files), "file")
				}
				return changeName(files[0].Change)
			},
			Detail: func(files changeChoice) string {
				if len(files) > 1 {
					return ""
				}
				return changeNote(files[0].Change)
			},
			Aside: func(files changeChoice) text.Line {
				return changeColumns(w.theme, files, w.changes.Picker.List().Items()[0])
			},
			Empty: func() string {
				if w.changes.Picker.List().Len() > 0 {
					return ""
				}
				return "Nothing has changed"
			},
			Choose: func(files changeChoice) {
				w.showDiff(workspace.DiffRequest{
					Workspace: w.changed, Path: files.path(), Mode: protocol.CompareAll, Format: protocol.DiffFormatRows,
				}, w.changes.Dialog)
			},
		},
	})
}

const readWorkspaceChanges = "read the workspace changes"

func (w *workspaceScreens) ShowWorkspaceChanges(path string) {
	w.tasks.announcing(w, "reading the workspace changes").session(workspaceQueryOperation,
		func(ctx context.Context) ([]workspace.Change, error) { return w.service.Changes(ctx, path) },
		func(changes []workspace.Change, err error) {
			switch {
			case err != nil:
				warnFailed(w, readWorkspaceChanges, err)
			case len(changes) == 0:
				w.Tell("nothing has changed in this workspace")
			default:
				w.changed = path
				w.changes.Show(changeChoices(changedFiles(changes)))
			}
		})
}

// followChanges keeps the list current, also while one of its diffs is read.
func (w *workspaceScreens) followChanges(files []workspace.FileDiff) {
	if w.changed == w.session.Workspace.Path {
		w.changes.Picker.List().SetItems(changeChoices(files))
	}
}
