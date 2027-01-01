package terminal

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/text"
)

const (
	matchColumns = 140
	// excerptLead and excerptBytes keep a match in view on a narrow row, and a
	// file without line endings out of the row.
	excerptLead  = 24
	excerptBytes = 512
	// Prefer some context above the selected line in a large file.
	linesBefore = 200
)

// filePlace is a line of a file.
type filePlace struct {
	path, version string
	// line counts from 1. Zero is the start of the file.
	line int
	// query is what was found there.
	query string
}

// filePlacePattern takes a column too, which compilers name.
var filePlacePattern = regexp.MustCompile(`^(.+?):(\d+)(?::\d+)?$`)

func parseFilePlace(argument string) (filePlace, error) {
	cursor := newCommandOptionCursor(argument)
	if _, option, err := cursor.Next(); option || err != nil {
		return filePlace{}, errCommandUsage
	}
	place := filePlace{path: cursor.Rest()}
	if place.path == "" {
		return filePlace{}, errCommandUsage
	}
	if named := filePlacePattern.FindStringSubmatch(place.path); named != nil {
		line, err := strconv.Atoi(named[2])
		if err != nil {
			return filePlace{}, errCommandUsage
		}
		place.path, place.line = named[1], line
	}
	return place, nil
}

func (w *workspaceScreens) buildMatchList() {
	w.matches = control.NewPickerDialog(control.PickerDialogConfig[protocol.Match]{
		Stack: w.stack, Title: "Matches", Columns: matchColumns, Stays: true, Dismissed: w.forgetChoice,
		Verb: control.Always[protocol.Match]("read file"),
		PickerConfig: control.PickerConfig[protocol.Match]{
			Placeholder: "search these matches", Paths: true,
			Key:   matchPlace,
			Label: matchPlace,
			Detail: func(match protocol.Match) string {
				excerpt, _ := w.excerpt(match)
				return excerpt
			},
			Matched: func(match protocol.Match) (label, detail []int) {
				_, found := w.excerpt(match)
				return nil, found
			},
			Choose: func(match protocol.Match) {
				w.readFile(w.searched.Workspace, filePlace{
					path: match.Path, version: match.Version, line: match.Span.StartLine, query: w.searched.Query,
				}, w.matches.Dialog)
			},
		},
	})
}

func matchPlace(match protocol.Match) string {
	return text.Printable(match.Path) + ":" + strconv.Itoa(match.Span.StartLine)
}

// excerpt is the text around a match, and the bytes of it that match.
func (w *workspaceScreens) excerpt(match protocol.Match) (string, []int) {
	line, found := match.Excerpt, []int(nil)
	start := len(line) - len(strings.TrimLeftFunc(line, unicode.IsSpace))
	column := 0
	for at := range line {
		column++
		if column >= match.Span.StartColumn && column < match.Span.EndColumn {
			found = append(found, at)
		}
		if column >= match.Span.EndColumn {
			break
		}
	}
	lead := ""
	if len(found) > 0 && found[0]-start > excerptLead {
		start = found[0] - excerptLead
		for !utf8.RuneStart(line[start]) {
			start++
		}
		lead = w.theme.Glyphs.Ellipsis
	}
	for i := range found {
		found[i] += len(lead) - start
	}
	return lead + strings.ToValidUTF8(line[start:min(start+excerptBytes, len(line))], ""), found
}

func (w *workspaceScreens) SearchWorkspace(root, argument string) error {
	request, err := parseSearchRequest(root, argument)
	if err != nil {
		return err
	}
	subject := cmp.Or(request.Path, "the files") + ` for "` + request.Query + `"`
	w.tasks.announcing(w, "searching "+subject).session(workspaceQueryOperation,
		func(ctx context.Context) (protocol.Search, error) { return w.service.Search(ctx, request) },
		func(result protocol.Search, err error) {
			switch {
			case err != nil:
				warnFailed(w, "search "+subject, err)
			case len(result.Data) == 0:
				w.Tell(noMatches(request, result))
			default:
				w.searched = request
				w.showMatches(result)
			}
		})
	return nil
}

func (w *workspaceScreens) showMatches(result protocol.Search) {
	var widest int
	for _, match := range result.Data {
		widest = max(widest, text.Width(matchPlace(match)))
	}
	w.matches.Picker.SetColumn(widest + control.ColumnGap)
	w.matches.Dialog.SetTitle(matchesTitle(w.searched, result))
	w.matches.Show(result.Data)
}

func matchesTitle(request workspace.SearchRequest, result protocol.Search) string {
	title := fmt.Sprintf("%d matches", len(result.Data))
	switch {
	case result.NextCursor != "":
		title = "The first " + title
	case len(result.Data) == 1:
		title = "1 match"
	}
	return subjectOf(title+` for "`+request.Query+`"`, " in ", request.Path)
}

func noMatches(request workspace.SearchRequest, result protocol.Search) string {
	said := subjectOf(`there are no matches for "`+request.Query+`"`, " in ", request.Path)
	if left := result.RemainingPaths + result.SkippedFiles; left > 0 {
		said += "; " + countedNoun(left, "file") + " could not be searched"
	}
	return said
}
