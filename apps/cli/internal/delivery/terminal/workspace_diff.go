package terminal

import (
	"strconv"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/diff"
	"github.com/Tangerg/oolong/ui/kit"
)

func workspaceDiffDocument(request workspace.DiffRequest, diff workspace.Diff) readerDocument {
	detail := string(request.Mode) + format.Separator + string(request.Format)
	if request.Path != "" {
		detail += format.Separator + request.Path
	}
	if diff.Truncated {
		detail += format.Separator + "truncated"
	}
	var baseline string
	switch diff.Baseline.Type {
	case protocol.DiffBaselineHead:
		baseline = "HEAD " + diff.Baseline.Commit + " → working tree, including untracked files"
	case protocol.DiffBaselineMergeBase:
		baseline = "Merge base " + diff.Baseline.Commit + " → working tree, tracked files only"
	case protocol.DiffBaselineEmptyTree:
		baseline = "Empty tree → working tree, including untracked files"
	}
	document := readerDocument{Title: "Workspace diff", Detail: detail, Sections: []toolSection{{Title: "Comparison", Style: toolSectionParagraph, Text: baseline}}}
	if request.Format == protocol.DiffFormatRaw {
		if diff.Patch != "" {
			document.Sections = append(document.Sections, toolSection{Title: "Changes", Style: toolSectionCode, Language: codeLanguageDiff, Text: diff.Patch})
		}
	} else {
		for _, file := range diff.Files {
			document.Sections = append(document.Sections, fileDiffSection(file))
		}
	}
	if len(document.Sections) == 1 {
		message := "No workspace differences."
		if diff.Truncated {
			message = "No complete file fits the requested row limit."
		}
		document.Sections = append(document.Sections, toolSection{Style: toolSectionParagraph, Text: message})
	}
	return document
}

func renderDiffRows(theme kit.Theme, rows []protocol.DiffRow) *kit.Code {
	lines := make([]kit.DiffRow, 0, len(rows))
	for _, row := range rows {
		if row.Type == protocol.DiffRowHunk {
			lines = append(lines, kit.DiffRow{Note: row.Text})
			continue
		}
		line := &diff.Line{Text: *row.Code, Old: row.LeftLine, New: row.RightLine}
		switch row.Type {
		case protocol.DiffRowAdded:
			line.Kind = diff.Added
		case protocol.DiffRowDeleted:
			line.Kind = diff.Removed
		case protocol.DiffRowContext:
			line.Kind = diff.Context
		}
		lines = append(lines, kit.DiffRow{Line: line})
		if row.NoNewline {
			lines = append(lines, kit.DiffRow{Note: "\\ No newline at end of file"})
		}
	}
	return kit.DiffCode(theme, lines)
}

func fileDiffSection(file workspace.FileDiff) toolSection {
	title := strconv.Quote(file.Path)
	if file.PreviousPath != "" {
		title = strconv.Quote(file.PreviousPath) + " → " + title
	}
	title += format.Separator + string(file.Status)
	if stat := file.Stat(); stat != "" {
		title += format.Separator + stat
	}
	if len(file.Rows) > 0 {
		return toolSection{Title: title, Style: toolSectionDiffRows, Rows: file.Rows}
	}
	text := "No text changes."
	switch {
	case file.NonUTF8Patch:
		text = "Text preview unavailable. The patch contains bytes outside UTF-8."
	case file.Binary:
		text = "Binary file."
	}
	return toolSection{Title: title, Style: toolSectionParagraph, Text: text}
}
