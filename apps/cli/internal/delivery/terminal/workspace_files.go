package terminal

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/dustin/go-humanize"
)

const (
	fileSizeColumns = 8
	fileAgeColumns  = 5
)

func (w *workspaceScreens) buildFileList() {
	w.files = control.NewPickerDialog(control.PickerDialogConfig[protocol.FileEntry]{
		Stack: w.stack, Title: "Files", Stays: true, Steady: true, Dismissed: w.forgetChoice,
		Verb: func(entry protocol.FileEntry) string {
			if entry.Kind == protocol.FileEntryDirectory {
				return "open"
			}
			return "read"
		},
		PickerConfig: control.PickerConfig[protocol.FileEntry]{
			Placeholder: "search files", Paths: true,
			Source: w.findFiles,
			Key:    func(entry protocol.FileEntry) string { return entry.Path },
			Label:  func(entry protocol.FileEntry) string { return text.Printable(w.fileName(entry)) },
			Aside:  func(entry protocol.FileEntry) text.Line { return text.Line{{Text: fileFacts(entry)}} },
			Matched: func(entry protocol.FileEntry) ([]int, []int) {
				return newNamedFile(text.Printable(w.fileName(entry))).matched(w.files.Picker.Query().Text()), nil
			},
			Empty: func() string {
				if w.listed.Narrowed() {
					return ""
				}
				return w.names.absence(w.files.Picker.Query().Text())
			},
			Choose: w.chooseFile,
		},
	})
}

// findFiles shows what is in the listed folder. A query also finds what is in
// the folders below, unless options have narrowed the list.
func (w *workspaceScreens) findFiles(_ context.Context, query string, deliver func(base.Matches[protocol.FileEntry])) {
	if query == "" {
		deliver(base.Matches[protocol.FileEntry]{Items: w.entries})
		return
	}
	below := &namedFiles{}
	if !w.listed.Narrowed() {
		below = w.names.search(fileFolder{workspace: w.listed.Workspace, path: w.listed.Path}, func() {
			if w.files.Picker.Query().Text() != "" {
				w.files.Refresh()
			}
		})
	}
	listed := make(map[string]protocol.FileEntry, len(w.entries))
	var names []namedFile
	for _, entry := range w.entries {
		name := newNamedFile(w.fileName(entry))
		listed[name.path] = entry
		if !below.has(name) {
			names = append(names, name)
		}
	}
	if below != nil {
		names = slices.Concat(names, below.files, below.folders)
	}
	found := rankFiles(names, query)
	if below == nil && len(found) == 0 {
		return
	}
	entries := make([]protocol.FileEntry, len(found))
	for i, name := range found {
		entry, known := listed[name.path]
		if !known {
			entry = w.entryBelow(name)
		}
		entries[i] = entry
	}
	matches := base.Matches[protocol.FileEntry]{Items: entries}
	if below != nil {
		matches.Err = below.err
	}
	deliver(matches)
}

func (w *workspaceScreens) entryBelow(name namedFile) protocol.FileEntry {
	folder, isFolder := strings.CutSuffix(name.path, "/")
	entry := protocol.FileEntry{Kind: protocol.FileEntryFile, Path: folder}
	if isFolder {
		entry.Kind = protocol.FileEntryDirectory
	}
	if w.listed.Path != "" {
		entry.Path = w.listed.Path + "/" + folder
	}
	return entry
}

// fileName is relative to the folder that is listed. Only the folder around
// that one has a shorter path.
func (w *workspaceScreens) fileName(entry protocol.FileEntry) string {
	folder := w.listed.Path
	if len(entry.Path) < len(folder) {
		return "../"
	}
	name := strings.TrimPrefix(entry.Path, folder+"/")
	if entry.Kind == protocol.FileEntryDirectory {
		name += "/"
	}
	return name
}

func fileFacts(entry protocol.FileEntry) string {
	if entry.Kind == protocol.FileEntryDirectory || entry.ModifiedAt.IsZero() {
		return ""
	}
	var size string
	switch entry.Kind {
	case protocol.FileEntrySymlink:
		size = "link"
	default:
		if bytes, err := strconv.ParseUint(entry.Bytes, 10, 64); err == nil {
			size = humanize.IBytes(bytes)
		}
	}
	return fmt.Sprintf("%*s%*s", fileSizeColumns, size, control.ColumnGap+fileAgeColumns, compactRelativeAge(entry.ModifiedAt))
}

func (w *workspaceScreens) BrowseWorkspace(root, argument string) error {
	request, err := parseFilesRequest(root, argument)
	if err != nil {
		return err
	}
	w.listFiles(request, w, nil)
	return nil
}

func (w *workspaceScreens) chooseFile(entry protocol.FileEntry) {
	folder := w.listed
	folder.Path = entry.Path
	switch entry.Kind {
	case protocol.FileEntryFile:
		w.readFile(folder.Workspace, filePlace{path: entry.Path, version: entry.Version}, w.files.Dialog)
	case protocol.FileEntrySymlink:
		// The list describes the link. Only Runtime knows what it leads to.
		w.listFiles(folder, w.files.Dialog, func() {
			w.readFile(folder.Workspace, filePlace{path: entry.Path}, w.files.Dialog)
		})
	default:
		w.listFiles(folder, w.files.Dialog, nil)
	}
}

// listFiles shows a folder, or runs otherwise when there is no folder to show.
func (w *workspaceScreens) listFiles(request workspace.FilesRequest, place control.Notices, otherwise func()) {
	subject := subjectOf("the files", " in ", request.Path)
	w.tasks.announcing(place, "loading "+subject).session(workspaceQueryOperation,
		func(ctx context.Context) (workspace.FileListing, error) { return w.service.Files(ctx, request) },
		func(listing workspace.FileListing, err error) {
			switch {
			case err == nil:
				request.Path = listing.Directory
				w.showFiles(request, listing)
			case otherwise != nil:
				otherwise()
			default:
				warnFailed(place, "load "+subject, err)
			}
		})
}

func (w *workspaceScreens) showFiles(request workspace.FilesRequest, listing workspace.FileListing) {
	left, entries, current := w.listed.Path, listing.Entries, 0
	if request.Path != "" {
		around := protocol.FileEntry{Kind: protocol.FileEntryDirectory, Path: folderAround(request.Path)}
		entries = slices.Concat([]protocol.FileEntry{around}, entries)
		current = min(1, len(listing.Entries))
	}
	// The folder that people come from is where they go on.
	current = max(current, slices.IndexFunc(entries, func(entry protocol.FileEntry) bool { return entry.Path == left }))
	w.listed, w.entries = request, entries
	w.files.Dialog.SetTitle(filesTitle(request))
	w.files.Search()
	w.files.Picker.List().Select(current)
	if listing.More {
		w.files.Dialog.Warn("there are more than these " + humanize.Comma(int64(len(listing.Entries))) + " files")
	}
}

func folderAround(name string) string {
	if folder := path.Dir(name); folder != "." {
		return folder
	}
	return ""
}

func filesTitle(request workspace.FilesRequest) string {
	title := "Files"
	if request.Glob != "" {
		title += " matching " + request.Glob
	}
	return subjectOf(title, " in ", request.Path)
}

// forgetChoice gives up what was chosen from a list that is closed.
func (w *workspaceScreens) forgetChoice() {
	w.tasks.operations.Cancel(workspaceQueryOperation)
	w.reader.forget()
}

func (w *workspaceScreens) ReadWorkspaceFile(root, argument string) error {
	place, err := parseFilePlace(argument)
	if err != nil {
		return err
	}
	w.readFile(root, place, nil)
	return nil
}

func (w *workspaceScreens) readFile(root string, place filePlace, list *control.Dialog) {
	w.reader.show(&readerQuery{subject: place.path, list: list, read: func(ctx context.Context) (readerDocument, error) {
		request := workspace.ReadRequest{Workspace: root, Path: place.path, Version: place.version}
		if place.line > 0 {
			request.Focus = &protocol.FileFocus{Line: place.line, Before: linesBefore}
		}
		content, err := w.service.Read(ctx, request)
		if err != nil {
			return readerDocument{}, err
		}
		document := readerDocument{Title: content.Path}
		var absence string
		switch {
		case content.FirstLine == 0:
			absence = "Line " + humanize.Comma(int64(max(place.line, 1))) + " is too long to show here."
		case content.FirstLine == 1 && content.Text == "" && !content.More:
			absence = "This file has no text."
		}
		if absence != "" {
			document.Sections = []toolSection{{Style: toolSectionParagraph, Text: absence}}
			return document, nil
		}
		document.start = readingStart{line: max(place.line-content.FirstLine, 0), query: place.query}
		document.Detail = fileWindow(content)
		document.Sections = []toolSection{{
			Style: toolSectionCode, Language: path.Base(content.Path), Text: content.Text,
			FirstLine: content.FirstLine, MarkedLine: place.line,
		}}
		return document, nil
	}})
}

func fileWindow(content workspace.FileContent) string {
	last := content.LastLine
	if content.FirstLine == 1 && !content.More {
		return countedNoun(last, "line")
	}
	window := "lines " + humanize.Comma(int64(content.FirstLine)) + "–" + humanize.Comma(int64(last))
	if content.More {
		window += format.Separator + "more with /read " + content.Path + ":" + strconv.Itoa(last+1)
	}
	return window
}
