package terminal

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type workspaceScreens struct {
	screenHost
	service Workspaces
	changes *pickerDialog[changeChoice]
	// changed is the workspace that changes lists.
	changed string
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

func (w *workspaceScreens) showDiff(request workspace.DiffRequest, list func()) {
	w.reader.show(&readerQuery{subject: subjectOf("the diff", " of ", request.Path), list: list,
		read: func(ctx context.Context) (readerDocument, error) {
			diff, err := w.service.Diff(ctx, request)
			if err != nil {
				return readerDocument{}, err
			}
			return workspaceDiffDocument(request, diff), nil
		}})
}

func (w *workspaceScreens) PreviewWorkspaceFile(root, argument string) error {
	selection, err := parseWorkspacePreviewSelection(argument)
	if err != nil {
		return err
	}
	lineRange, err := workspace.NewReadLineRange(1, selection.lines)
	if err != nil {
		return err
	}
	request := workspace.ReadRequest{
		Workspace: root, Path: selection.path,
		Range: lineRange, ByteLimit: workspace.DefaultReadByteLimit(),
	}
	w.runWorkspaceQuery("the preview of "+request.Path,
		func(ctx context.Context) (readerDocument, error) {
			content, err := w.service.Read(ctx, request)
			if err != nil {
				return readerDocument{}, err
			}
			detail := fmt.Sprintf("%s · %s", request.Path, content.Window())
			if content.Truncated {
				detail += format.Separator + "truncated"
			}
			return fileDocument("File preview", detail, content, request.Path), nil
		})
	return nil
}

func (w *workspaceScreens) SearchWorkspace(root, argument string) error {
	selection, err := parseWorkspaceSearchSelection(argument)
	if err != nil {
		return err
	}
	request := workspace.SearchRequest{
		Workspace: root, Query: selection.query, Path: selection.path, Limit: selection.limit,
		ScanAll: selection.scanAll,
	}
	w.runWorkspaceQuery(subjectOf("the search results", " in ", request.Path),
		func(ctx context.Context) (readerDocument, error) {
			result, err := w.service.Search(ctx, request)
			if err != nil {
				return readerDocument{}, err
			}
			lines := make([]string, 0, len(result.Data))
			for _, match := range result.Data {
				lines = append(lines, fmt.Sprintf("%s:%d  %s", match.Path, match.Span.StartLine, match.Excerpt))
			}
			detail := workspaceSearchSummary(result)
			if request.Path != "" {
				detail += format.Separator + request.Path
			}
			return paragraphDocument("Workspace search · "+request.Query, detail, lines), nil
		})
	return nil
}

func workspaceSearchSummary(result protocol.Search) string {
	detail := fmt.Sprintf("%d matches", len(result.Data))
	if result.NextCursor != "" {
		detail += " shown · more available"
	}
	if result.Partial {
		detail += fmt.Sprintf(" · %d paths left · %d files skipped", result.RemainingPaths, result.SkippedFiles)
	}
	return detail
}

func (w *workspaceScreens) BrowseWorkspace(root, argument string) error {
	selection, err := parseWorkspaceFilesSelection(argument)
	if err != nil {
		return err
	}
	request := workspace.FilesRequest{
		Workspace: root, Path: selection.path, Glob: selection.glob,
		Recursive: selection.recursive, IncludeIgnored: selection.includeIgnored,
	}
	w.runWorkspaceQuery(subjectOf("the files", " in ", request.Path),
		func(ctx context.Context) (readerDocument, error) {
			listing, err := w.service.Files(ctx, request)
			if err != nil {
				return readerDocument{}, err
			}
			lines := make([]string, 0, len(listing.Entries))
			for _, entry := range listing.Entries {
				kind := string(entry.Kind)
				if entry.Kind == protocol.FileEntryDirectory {
					kind = "dir"
				}
				line := fmt.Sprintf("%-7s %s", kind, entry.Path)
				var metadata []string
				if entry.Bytes != "" {
					metadata = append(metadata, entry.Bytes+" B")
				}
				if !entry.ModifiedAt.IsZero() {
					metadata = append(metadata, entry.ModifiedAt.Format(time.RFC3339Nano))
				}
				if len(metadata) > 0 {
					line += "  · " + strings.Join(metadata, format.Separator)
				}
				lines = append(lines, line)
			}
			details := []string{fmt.Sprintf("%d entries", len(listing.Entries))}
			if request.Glob != "" {
				details = append(details, "glob "+request.Glob)
			}
			if request.Recursive {
				details = append(details, "recursive")
			}
			if request.IncludeIgnored {
				details = append(details, "including ignored")
			}
			title := "Workspace files"
			if request.Path != "" {
				title += format.Separator + request.Path
			}
			return textDocument(title, strings.Join(details, format.Separator), strings.Join(lines, "\n")), nil
		})
	return nil
}

func (w *workspaceScreens) ReadWorkspaceFile(root, argument string) error {
	selection, err := parseWorkspaceReadSelection(argument)
	if err != nil {
		return err
	}
	request := workspace.ReadRequest{
		Workspace: root, Path: selection.path,
		Range: selection.lineRange, ByteLimit: selection.byteLimit,
	}
	w.runWorkspaceQuery(request.Path,
		func(ctx context.Context) (readerDocument, error) {
			content, err := w.service.Read(ctx, request)
			if err != nil {
				return readerDocument{}, err
			}
			detail := content.Window()
			if content.Truncated {
				detail += format.Separator + "truncated"
			}
			return fileDocument("Workspace file", detail, content, request.Path), nil
		})
	return nil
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

func fileDocument(title, detail string, content workspace.FileContent, path string) readerDocument {
	return readerDocument{Title: title, Detail: detail, Sections: []toolSection{{
		Title: contentSectionTitle, Style: toolSectionCode, Language: filepath.Base(path), Text: content.Content, FirstLine: max(1, content.StartLine),
	}}}
}

func textDocument(title, detail, text string) readerDocument {
	return readerDocument{Title: title, Detail: detail, Sections: []toolSection{{
		Title: contentSectionTitle, Style: toolSectionCode, Language: codeLanguagePlain, Text: text,
	}}}
}
