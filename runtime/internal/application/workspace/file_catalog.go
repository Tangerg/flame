package workspace

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"

	"github.com/Tangerg/flame/sdk/go/pagination"
)

const (
	fileCatalogNamespace = "files.list.recursive"
	maxNameQueryBytes    = 4096
)

type FileCatalogPlan struct {
	FileCatalogSelection
	limit, offset int
	filters       []string
	nameQuery     NameQuery
	revision      string
}

func newFileCatalogPlan(workspaceID string, input FileListInput) (FileCatalogPlan, error) {
	plan := FileCatalogPlan{FileCatalogSelection: input.FileCatalogSelection, limit: input.Limit, revision: input.Revision, nameQuery: NewNameQuery(input.NameQuery), filters: []string{workspaceID, input.Path, input.Glob, input.NameQuery, strconv.FormatBool(input.IncludeIgnored)}}
	anchor, err := pagination.Decode(input.Cursor, fileCatalogNamespace, plan.filters)
	if err != nil {
		return FileCatalogPlan{}, ErrPageCursor
	}
	if len(anchor) > 0 {
		if len(anchor) != 2 || anchor[0] == "" {
			return FileCatalogPlan{}, ErrPageCursor
		}
		if input.Revision != "" && input.Revision != anchor[0] {
			return FileCatalogPlan{}, ErrWorkspaceChanged
		}
		plan.revision = anchor[0]
		plan.offset, err = strconv.Atoi(anchor[1])
		if err != nil || plan.offset <= 0 {
			return FileCatalogPlan{}, ErrPageCursor
		}
	}
	return plan, nil
}

func (p FileCatalogPlan) ReadPage(ctx context.Context, entries []FileEntry, revision string) (FilePage, error) {
	if p.revision != "" && p.revision != revision {
		return FilePage{}, ErrWorkspaceChanged
	}
	type candidate struct {
		entry FileEntry
		match nameMatch
	}
	included := make([]candidate, 0, len(entries))
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return FilePage{}, err
		}
		if match := p.nameQuery.match(entry.Path); match != noMatch {
			included = append(included, candidate{entry, match})
		}
	}
	slices.SortFunc(included, func(a, b candidate) int {
		if len(p.nameQuery) > 0 {
			return cmp.Or(
				cmp.Compare(a.match, b.match),
				cmp.Compare(len(path.Base(a.entry.Path)), len(path.Base(b.entry.Path))),
				cmp.Compare(a.entry.Path, b.entry.Path),
			)
		}
		if a.entry.Kind != b.entry.Kind {
			if a.entry.Kind == FileEntryDir {
				return -1
			}
			if b.entry.Kind == FileEntryDir {
				return 1
			}
		}
		return cmp.Compare(a.entry.Path, b.entry.Path)
	})
	if p.offset > 0 && p.offset >= len(included) {
		return FilePage{}, ErrPageCursor
	}
	end := min(p.offset+p.limit, len(included))
	page := FilePage{Entries: make([]FileEntry, 0, end-p.offset), Revision: revision}
	for _, candidate := range included[p.offset:end] {
		page.Entries = append(page.Entries, candidate.entry)
	}
	page.ScannedEntries = len(entries)
	page.ExcludedEntries = len(entries) - len(included)
	if end < len(included) {
		next, err := pagination.Encode(fileCatalogNamespace, p.filters, []string{revision, strconv.Itoa(end)})
		if err != nil {
			return FilePage{}, fmt.Errorf("workspace: encode file page: %w", err)
		}
		page.NextCursor = next
	}
	return page, nil
}
