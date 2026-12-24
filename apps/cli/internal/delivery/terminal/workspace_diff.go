package terminal

import (
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func workspaceDiffDocument(request workspace.DiffRequest, diff workspace.Diff) readerDocument {
	document := readerDocument{Title: "Workspace changes"}
	if request.Path != "" {
		document.Title = "Changes in " + request.Path
	}
	for _, file := range diff.Files {
		document.Sections = append(document.Sections, toolSection{Title: changeTitle(file.Change), Style: toolSectionChange, Change: file})
	}
	files := countedNoun(len(diff.Files), "file")
	if len(diff.Files) == 1 && diff.Files[0].Path == request.Path {
		document.Title, document.Sections[0].Title, files = document.Sections[0].Title, "", ""
	}
	if len(diff.Files) == 0 {
		files = ""
	}
	document.Detail = strings.Join(nonEmptyStrings([]string{files, lineCount(diff.Files...), comparedWith(diff.Comparison)}), format.Separator)
	if diff.Patch != "" {
		document.Sections = append(document.Sections, toolSection{Style: toolSectionCode, Language: codeLanguageDiff, Text: diff.Patch})
	}
	var note string
	switch shown := len(document.Sections) > 0; {
	case shown && diff.Truncated:
		note = "More has changed than fits here. /diff with a path shows one file."
	case diff.Truncated:
		note = "No complete file fits the requested row limit."
	case !shown:
		note = "Nothing has changed."
	}
	if note != "" {
		document.Sections = append(document.Sections, toolSection{Style: toolSectionParagraph, Text: note})
	}
	return document
}

const shortCommitLength = 7

func comparedWith(comparison protocol.Comparison) string {
	short := func(commit string) string { return commit[:min(len(commit), shortCommitLength)] }
	switch comparison.Before {
	case protocol.BeforeHead:
		return "since HEAD " + short(comparison.Head)
	case protocol.BeforeMergeBase:
		return "since merge base " + short(comparison.BaseCommit)
	default:
		return "before the first commit"
	}
}
