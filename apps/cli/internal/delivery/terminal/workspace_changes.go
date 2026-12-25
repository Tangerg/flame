package terminal

import (
	"context"
	"slices"
	"strings"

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
	w.changes = newPickerDialog(pickerDialogConfig[changeChoice]{
		stack: w.stack, title: "Workspace changes", verb: always[changeChoice]("read diff"), stays: true, dismissed: w.forgetChoice,
		pickerConfig: pickerConfig[changeChoice]{
			placeholder: "search changed files", paths: true,
			key: changeChoice.path,
			label: func(files changeChoice) string {
				if len(files) > 1 {
					return "All " + countedNoun(len(files), "file")
				}
				return changeName(files[0].Change)
			},
			detail: func(files changeChoice) string {
				if len(files) > 1 {
					return ""
				}
				return changeNote(files[0].Change)
			},
			aside: func(files changeChoice) text.Line {
				return changeColumns(w.theme, files, w.changes.picker.List().Items()[0])
			},
			empty: func() string {
				if w.changes.picker.List().Len() > 0 {
					return ""
				}
				return "Nothing has changed"
			},
			choose: func(files changeChoice) {
				w.showDiff(workspace.DiffRequest{
					Workspace: w.changed, Path: files.path(), Mode: protocol.CompareAll, Format: protocol.DiffFormatRows,
				}, w.changes.dialog)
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
				w.tell("nothing has changed in this workspace")
			default:
				w.changed = path
				w.changes.show(changeChoices(changedFiles(changes)))
			}
		})
}

// followChanges keeps the list current, also while one of its diffs is read.
func (w *workspaceScreens) followChanges(files []workspace.FileDiff) {
	if w.changed == w.session.current.Workspace.Path {
		w.changes.picker.List().SetItems(changeChoices(files))
	}
}
