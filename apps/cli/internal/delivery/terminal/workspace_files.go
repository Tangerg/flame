package terminal

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/dustin/go-humanize"
)

const (
	fileSizeColumns = 8
	fileAgeColumns  = 5
)

func (w *workspaceScreens) buildFileList() {
	w.files = newPickerDialog(pickerDialogConfig[protocol.FileEntry]{
		stack: w.stack, title: "Files", stays: true, steady: true, dismissed: w.forgetChoice,
		verb: func(entry protocol.FileEntry) string {
			if entry.Kind == protocol.FileEntryDirectory {
				return "open"
			}
			return "read"
		},
		pickerConfig: pickerConfig[protocol.FileEntry]{
			placeholder: "search files", paths: true,
			key:   func(entry protocol.FileEntry) string { return entry.Path },
			label: w.fileName,
			aside: func(entry protocol.FileEntry) text.Line { return text.Line{{Text: fileFacts(entry)}} },
			empty: func() string {
				if w.files.picker.List().Len() > 0 {
					return ""
				}
				return "This folder is empty"
			},
			choose: w.chooseFile,
		},
	})
}

// fileName is relative to the folder that is listed. Only the folder around
// that one has a shorter path.
func (w *workspaceScreens) fileName(entry protocol.FileEntry) string {
	folder := w.listed.Path
	if len(entry.Path) < len(folder) {
		return "../"
	}
	name := text.Printable(strings.TrimPrefix(entry.Path, folder+"/"))
	if entry.Kind == protocol.FileEntryDirectory {
		name += "/"
	}
	return name
}

func fileFacts(entry protocol.FileEntry) string {
	var size string
	switch entry.Kind {
	case protocol.FileEntryDirectory:
		return ""
	case protocol.FileEntrySymlink:
		size = "link"
	default:
		if bytes, err := strconv.ParseUint(entry.Bytes, 10, 64); err == nil {
			size = humanize.IBytes(bytes)
		}
	}
	return fmt.Sprintf("%*s%*s", fileSizeColumns, size, columnGap+fileAgeColumns, compactRelativeAge(entry.ModifiedAt))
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
	read := func() { w.readFile(w.listed.Workspace, filePlace{path: entry.Path}, w.files.dialog) }
	folder := w.listed
	folder.Path = entry.Path
	switch entry.Kind {
	case protocol.FileEntryFile:
		read()
	case protocol.FileEntrySymlink:
		// Only Runtime knows what a link leads to.
		w.listFiles(folder, w.files.dialog, read)
	default:
		w.listFiles(folder, w.files.dialog, nil)
	}
}

// listFiles shows a folder, or runs otherwise when there is no folder to show.
func (w *workspaceScreens) listFiles(request workspace.FilesRequest, place notices, otherwise func()) {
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
	w.listed = request
	w.files.dialog.SetTitle(filesTitle(request))
	w.files.show(entries)
	w.files.picker.List().Select(current)
	if listing.More {
		w.files.dialog.warn("there are more than these " + format.Thousands(int64(len(listing.Entries))) + " files")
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

func (w *workspaceScreens) readFile(root string, place filePlace, list *dialogFrame) {
	w.reader.show(&readerQuery{subject: place.path, list: list, read: func(ctx context.Context) (readerDocument, error) {
		request := workspace.ReadRequest{Workspace: root, Path: place.path}
		content, err := w.service.Read(ctx, request)
		if err == nil && content.More && place.line > content.LastLine() {
			request.FirstLine = max(place.line-linesBefore, 1)
			content, err = w.service.Read(ctx, request)
		}
		if err != nil {
			return readerDocument{}, err
		}
		document := readerDocument{Title: content.Path, start: place.in(content)}
		if strings.TrimSpace(content.Text) == "" {
			absence := "This file has no text."
			if content.More {
				absence = "Line " + format.Thousands(int64(max(request.FirstLine, 1))) + " is too long to show here."
			}
			document.Sections = []toolSection{{Style: toolSectionParagraph, Text: absence}}
			return document, nil
		}
		document.Detail = fileWindow(content)
		document.Sections = []toolSection{{
			Style: toolSectionCode, Language: path.Base(content.Path), Text: content.Text,
			FirstLine: content.FirstLine, MarkedLine: place.line,
		}}
		return document, nil
	}})
}

func fileWindow(content workspace.FileContent) string {
	last := content.LastLine()
	if content.FirstLine == 1 && !content.More {
		return countedNoun(last, "line")
	}
	window := "lines " + format.Thousands(int64(content.FirstLine)) + "–" + format.Thousands(int64(last))
	if content.More {
		window += format.Separator + "more with /read " + content.Path + ":" + strconv.Itoa(last+1)
	}
	return window
}
