package terminal

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type workspaceScreens struct {
	screenHost
	service     Workspaces
	changesView *readerQuery
}

func (w *workspaceScreens) ShowWorkspaces() {
	w.runWorkspaceQuery("loading workspaces",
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

func (w *workspaceScreens) ShowWorkspaceChanges(path string) {
	view := &readerQuery{status: "loading workspace changes", read: func(ctx context.Context) (readerDocument, error) {
		changes, err := w.service.Changes(ctx, path)
		if err != nil {
			return readerDocument{}, err
		}
		return workspaceChangesDocument(path, changes), nil
	}}
	if path == w.session.current.Workspace.Path {
		w.changesView = view
	}
	w.reader.show(view)
}

func (w *workspaceScreens) ShowWorkspaceDiff(root, argument string) error {
	selection, err := parseWorkspaceDiffSelection(argument)
	if err != nil {
		return err
	}
	w.showDiff(workspace.DiffRequest{
		Workspace: root, Path: selection.path,
		Mode: selection.mode, Format: selection.format, RowLimit: selection.limit,
	})
	return nil
}

func (w *workspaceScreens) showDiff(request workspace.DiffRequest) {
	w.runWorkspaceQuery("loading workspace diff",
		func(ctx context.Context) (readerDocument, error) {
			diff, err := w.service.Diff(ctx, request)
			if err != nil {
				return readerDocument{}, err
			}
			return workspaceDiffDocument(request, diff), nil
		})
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
	w.runWorkspaceQuery("loading file preview",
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
	w.runWorkspaceQuery("searching workspace",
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
	w.runWorkspaceQuery("browsing workspace",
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
	w.runWorkspaceQuery("reading workspace file",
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

func (w *workspaceScreens) runWorkspaceQuery(status string, read func(context.Context) (readerDocument, error)) {
	w.reader.show(&readerQuery{status: status, read: read})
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

func workspaceChangesDocument(path string, changes []workspace.Change) readerDocument {
	ordered := append([]workspace.Change(nil), changes...)
	sort.Slice(ordered, func(left, right int) bool { return ordered[left].Path < ordered[right].Path })
	lines := make([]string, 0, len(ordered))
	for _, change := range ordered {
		pathLabel := change.Path
		if change.PreviousPath != "" {
			pathLabel = change.PreviousPath + " → " + change.Path
		}
		stat := change.Stat()
		if stat != "" {
			stat = "  " + stat
		}
		lines = append(lines, fmt.Sprintf("%-10s %s%s", change.Status, pathLabel, stat))
	}
	return paragraphDocument("Workspace changes", countedNoun(len(changes), "file")+format.Separator+path, lines)
}

func (w *workspaceScreens) showChanges(changes []workspace.Change, err error) {
	if err != nil {
		w.reader.update(w.changesView, paragraphDocument("Workspace changes", "unavailable", []string{err.Error()}))
		return
	}
	w.reader.update(w.changesView, workspaceChangesDocument(w.session.current.Workspace.Path, changes))
}
