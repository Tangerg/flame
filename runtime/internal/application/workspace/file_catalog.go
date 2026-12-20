package workspace

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/sdk/go/pagination"
)

const (
	fileCatalogNamespace = "files.list.recursive"
	maxNameQueryBytes    = 4096
)

type FileCatalogPlan struct {
	FileCatalogSelection
	limit, offset       int
	filters             []string
	nameQuery, revision string
}

func newFileCatalogPlan(workspaceID string, input FileListInput) (FileCatalogPlan, error) {
	plan := FileCatalogPlan{FileCatalogSelection: input.FileCatalogSelection, limit: input.Limit, revision: input.Revision, nameQuery: input.NameQuery, filters: []string{workspaceID, input.Path, input.Glob, input.NameQuery, strconv.FormatBool(input.IncludeIgnored)}}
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

func MatchFileName(name, query string) bool {
	return query == "" || strings.Contains(strings.ToLower(path.Base(name)), strings.ToLower(query))
}

func (p FileCatalogPlan) ReadPage(ctx context.Context, entries []FileEntry, revision string) (FilePage, error) {
	if p.revision != "" && p.revision != revision {
		return FilePage{}, ErrWorkspaceChanged
	}
	included := entries[:0]
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return FilePage{}, err
		}
		if MatchFileName(entry.Path, p.nameQuery) {
			included = append(included, entry)
		}
	}
	slices.SortFunc(included, func(a, b FileEntry) int {
		if a.Kind != b.Kind {
			if a.Kind == FileEntryDir {
				return -1
			}
			if b.Kind == FileEntryDir {
				return 1
			}
		}
		return cmp.Compare(a.Path, b.Path)
	})
	if p.offset > 0 && p.offset >= len(included) {
		return FilePage{}, ErrPageCursor
	}
	end := min(p.offset+p.limit, len(included))
	page := FilePage{Entries: included[p.offset:end], Revision: revision}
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
