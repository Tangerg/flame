package terminal

import (
	"context"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type workspaceScreens struct {
	screenHost
	service Workspaces
	names   *fileNames
	changes *pickerDialog[changeChoice]
	// changed is the workspace that changes lists.
	changed string
	files   *pickerDialog[protocol.FileEntry]
	// listed is what files shows, and entries are what is in there.
	listed  workspace.FilesRequest
	entries []protocol.FileEntry
	matches *pickerDialog[protocol.Match]
	// searched is what matches answers.
	searched workspace.SearchRequest
}

func (w *workspaceScreens) ShowWorkspaces() {
	w.runWorkspaceQuery("the workspaces",
		func(ctx context.Context) (readerDocument, error) {
			values, err := w.service.List(ctx)
			if err != nil {
				return readerDocument{}, err
			}
			if len(values) == 0 {
				return paragraphDocument("Runtime workspaces", "", []string{"Runtime has not opened a workspace yet."}), nil
			}
			table := factTable{columns: []factColumn{{}, {title: "Path"}, {title: "Repository"}, {title: "Sessions", number: true}, {title: "Last active"}}}
			for _, value := range values {
				path, repository, active := value.Workspace.Path, value.Workspace.RepositoryRoot, ""
				if !value.Workspace.IsAvailable() {
					path += " (missing)"
				}
				if repository == value.Workspace.Path {
					repository = ""
				}
				if value.LastActive != nil {
					active = value.LastActive.Local().Format(factTimeLayout)
				}
				table.rows = append(table.rows, []string{value.Name, path, repository, strconv.Itoa(value.Sessions), active})
			}
			return readerDocument{Title: "Runtime workspaces", Sections: []toolSection{table.section("")}}, nil
		})
}

func (w *workspaceScreens) ShowWorkspaceDiff(root, argument string) error {
	selection, err := parseWorkspaceDiffSelection(argument)
	if err != nil {
		return err
	}
	w.showDiff(workspace.DiffRequest{
		Workspace: root, Path: selection.path,
		Mode: selection.mode, Format: selection.format, RowLimit: selection.limit,
	}, nil)
	return nil
}

func (w *workspaceScreens) showDiff(request workspace.DiffRequest, list *dialogFrame) {
	w.reader.show(&readerQuery{subject: subjectOf("the diff", " of ", request.Path), list: list,
		read: func(ctx context.Context) (readerDocument, error) {
			diff, err := w.service.Diff(ctx, request)
			if err != nil {
				return readerDocument{}, err
			}
			return workspaceDiffDocument(request, diff), nil
		}})
}

// subjectOf names the path that the user gave, which may be what is wrong.
func subjectOf(content, relation, path string) string {
	if path == "" {
		return content
	}
	return content + relation + path
}

func (w *workspaceScreens) runWorkspaceQuery(subject string, read func(context.Context) (readerDocument, error)) {
	w.reader.show(&readerQuery{subject: subject, read: read})
}

func paragraphDocument(title, detail string, lines []string) readerDocument {
	text := strings.Join(lines, "\n")
	if strings.TrimSpace(text) == "" {
		text = "No results."
	}
	return readerDocument{Title: title, Detail: detail, Sections: []toolSection{{Style: toolSectionParagraph, Text: text}}}
}
