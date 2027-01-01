package terminal

import (
	json "encoding/json/v2"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/diff"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
	"github.com/Tangerg/scope/tools/fs"
	"github.com/bluekeyes/go-gitdiff/gitdiff"
)

// requestedChanges is what an edit or a patch asks for in each file. A patch
// that cannot be read has none.
func requestedChanges(name builtin.Name, arguments []byte) []workspace.FileDiff {
	switch name {
	case builtin.Edit:
		var request fs.EditRequest
		if json.Unmarshal(arguments, &request) == nil && request.Path != "" && request.OldString != request.NewString {
			return []workspace.FileDiff{replacedText(request)}
		}
	case builtin.ApplyPatch:
		var request fs.ApplyPatchRequest
		if json.Unmarshal(arguments, &request) == nil {
			return patchedFiles(request.Patch)
		}
	}
	return nil
}

func replacesEveryMatch(name builtin.Name, arguments []byte) bool {
	var request fs.EditRequest
	return name == builtin.Edit && json.Unmarshal(arguments, &request) == nil && request.ReplaceAll
}

// replacedText has no line numbers, because the request does not say where in
// the file its text stands.
func replacedText(request fs.EditRequest) workspace.FileDiff {
	file := workspace.FileDiff{Change: workspace.Change{Path: request.Path, Status: protocol.ChangeModified}}
	var added, removed int
	joinsNextLine := strings.HasSuffix(request.OldString, "\n") != strings.HasSuffix(request.NewString, "\n")
	before, after := slices.Collect(strings.Lines(request.OldString)), slices.Collect(strings.Lines(request.NewString))
	for _, line := range diff.Between(before, after) {
		content, ended := strings.CutSuffix(line.Text, "\n")
		row := protocol.DiffRow{Kind: protocol.DiffRowContext, Text: content, NoNewline: joinsNextLine && !ended}
		switch line.Kind {
		case diff.Added:
			row.Kind = protocol.DiffRowAdded
			added++
		case diff.Removed:
			row.Kind = protocol.DiffRowDeleted
			removed++
		case diff.Context:
		}
		file.Rows = append(file.Rows, row)
	}
	file.Added, file.Removed = &added, &removed
	return file
}

const (
	gitHeader = "diff --git "
	nullPath  = "/dev/null"
)

func patchedFiles(patch string) []workspace.FileDiff {
	patch = strings.ReplaceAll(patch, "\r\n", "\n")
	parsed, _, err := gitdiff.Parse(strings.NewReader(patch))
	if err != nil {
		return nil
	}
	// Only the names of a Git header come without their a/ and b/.
	git := strings.HasPrefix(patch, gitHeader) || strings.Contains(patch, "\n"+gitHeader)
	name := func(path string) string {
		if path == nullPath {
			return ""
		}
		if rest, ok := strings.CutPrefix(path, "a/"); ok && !git {
			return rest
		}
		if rest, ok := strings.CutPrefix(path, "b/"); ok && !git {
			return rest
		}
		return path
	}
	files := make([]workspace.FileDiff, len(parsed))
	for i, file := range parsed {
		before, after := name(file.OldName), name(file.NewName)
		change := workspace.Change{Path: after, Status: protocol.ChangeModified, Binary: file.IsBinary}
		if file.IsBinary {
			files[i].Reason = protocol.DiffReasonBinary
		}
		switch {
		case file.IsNew || before == "":
			change.Status = protocol.ChangeAdded
		case file.IsDelete || after == "":
			change.Path, change.Status = before, protocol.ChangeDeleted
		case before != after:
			change.PreviousPath, change.Status = before, protocol.ChangeRenamed
		}
		var added, removed int
		for _, fragment := range file.TextFragments {
			added += int(fragment.LinesAdded)
			removed += int(fragment.LinesDeleted)
			files[i].Rows = append(files[i].Rows, fragmentRows(fragment)...)
		}
		change.Added, change.Removed = &added, &removed
		files[i].Change = change
	}
	return files
}

func fragmentRows(fragment *gitdiff.TextFragment) []protocol.DiffRow {
	rows := append(make([]protocol.DiffRow, 0, len(fragment.Lines)+1), protocol.DiffRow{Kind: protocol.DiffRowHunk, Text: fragment.Header()})
	left, right := int(fragment.OldPosition), int(fragment.NewPosition)
	for _, line := range fragment.Lines {
		row := protocol.DiffRow{Kind: protocol.DiffRowContext, Text: strings.TrimSuffix(line.Line, "\n"), NoNewline: line.NoEOL()}
		switch line.Op {
		case gitdiff.OpAdd:
			row.Kind = protocol.DiffRowAdded
		case gitdiff.OpDelete:
			row.Kind = protocol.DiffRowDeleted
		case gitdiff.OpContext:
		}
		if line.Old() {
			row.LeftLine = left
			left++
		}
		if line.New() {
			row.RightLine = right
			right++
		}
		rows = append(rows, row)
	}
	return rows
}

func changeName(change workspace.Change) string {
	name := text.Printable(change.Path)
	if change.Status == protocol.ChangeRenamed {
		name = text.Printable(change.PreviousPath) + " → " + name
	}
	return name
}

// changeNote says what became of a file beyond an edit.
func changeNote(change workspace.Change) string {
	switch {
	case change.Status == protocol.ChangeAdded:
		return "new file"
	case change.Status != protocol.ChangeModified && change.Status != protocol.ChangeRenamed:
		return string(change.Status)
	case change.Binary:
		return "binary"
	default:
		return ""
	}
}

func changeTitle(change workspace.Change) string {
	return strings.Join(nonEmptyStrings([]string{changeName(change), changeNote(change)}), format.Separator)
}

func changedLines(files []workspace.FileDiff) (added, removed int) {
	for _, file := range files {
		if file.Added != nil {
			added += *file.Added
		}
		if file.Removed != nil {
			removed += *file.Removed
		}
	}
	return added, removed
}

func changeCount(theme kit.Theme, files ...workspace.FileDiff) text.Line {
	added, removed := countedLines(theme, files)
	if len(added) > 0 && len(removed) > 0 {
		added = append(added, text.Span{Text: " "})
	}
	return append(added, removed...)
}

// changeColumns lines the count of files up with that of all of them, which
// takes the most room.
func changeColumns(theme kit.Theme, files, all []workspace.FileDiff) text.Line {
	added, removed := countedLines(theme, files)
	mostAdded, mostRemoved := countedLines(theme, all)
	pad := func(count text.Line, room int) text.Line {
		return append(text.Line{{Text: strings.Repeat(" ", room-count.Width())}}, count...)
	}
	return append(pad(added, mostAdded.Width()), pad(removed, mostRemoved.Width()+1)...)
}

func countedLines(theme kit.Theme, files []workspace.FileDiff) (added, removed text.Line) {
	more, fewer := changedLines(files)
	if more > 0 {
		added = text.Line{{Text: fmt.Sprintf("+%d", more), Style: grid.Style{FG: theme.Added.FG}}}
	}
	if fewer > 0 {
		removed = text.Line{{Text: fmt.Sprintf("-%d", fewer), Style: grid.Style{FG: theme.Removed.FG}}}
	}
	return added, removed
}

func lineCount(files ...workspace.FileDiff) string {
	return changeCount(kit.Theme{}, files...).String()
}

// changedSource draws at most limit rows of a change.
func changedSource(look reading.Look, file workspace.FileDiff, limit int) grid.Drawable {
	if len(file.Rows) > 0 {
		shown := file.Rows[:min(limit, len(file.Rows))]
		return newDiff(look, file.Path, shown, len(file.Rows)-len(shown))
	}
	return kit.NewParagraph(withoutRows(file.Reason), look.Theme.Muted)
}

func withoutRows(reason protocol.DiffReason) string {
	switch reason {
	case protocol.DiffReasonBinary:
		return "Binary file."
	case protocol.DiffReasonNonUTF8:
		return "The change contains bytes that are not UTF-8 text."
	case protocol.DiffReasonConflict:
		return "This file has a merge conflict. /read shows both sides."
	case protocol.DiffReasonRepository:
		return "This folder is a Git repository of its own."
	default:
		return "No text changes."
	}
}

// patchText writes changes the way Git does, for a copy that can be applied.
func patchText(files ...workspace.FileDiff) string {
	marks := map[protocol.DiffRowKind]string{protocol.DiffRowContext: " ", protocol.DiffRowAdded: "+", protocol.DiffRowDeleted: "-"}
	var out strings.Builder
	for _, file := range files {
		before, after := "a/"+file.Path, "b/"+file.Path
		switch file.Status {
		case protocol.ChangeAdded, protocol.ChangeUntracked:
			before = nullPath
		case protocol.ChangeDeleted:
			after = nullPath
		case protocol.ChangeRenamed:
			before = "a/" + file.PreviousPath
			fmt.Fprintf(&out, "%s%s %s\nrename from %s\nrename to %s\n", gitHeader, before, after, file.PreviousPath, file.Path)
		case protocol.ChangeModified, protocol.ChangeConflict:
		}
		if len(file.Rows) > 0 {
			fmt.Fprintf(&out, "--- %s\n+++ %s\n", before, after)
		}
		for _, row := range file.Rows {
			out.WriteString(marks[row.Kind] + row.Text + "\n")
			if row.NoNewline {
				out.WriteString("\\ No newline at end of file\n")
			}
		}
	}
	return out.String()
}
