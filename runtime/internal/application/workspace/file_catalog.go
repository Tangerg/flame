package workspace

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/pagination"
)

const (
	fileCatalogNamespace = "workspace.file-catalog"
	maxNameQueryBytes    = 4096
)

type FileCatalogPlan struct {
	FileCatalogSelection
	limit   int
	filters []string
	search  *fileNameSearch
	after   *fileCatalogKey
}

type fileNameSearch struct {
	exact string
	query []rune
}

type fileCatalogKey struct {
	path   string
	group  int
	score  int
	length int
}

func newFileCatalogPlan(root string, input FileListInput) (FileCatalogPlan, error) {
	limit, err := input.Limit.Resolve(defaultFileListPageLimit)
	if err != nil {
		return FileCatalogPlan{}, fmt.Errorf("%w: %w", ErrPageLimit, err)
	}
	plan := FileCatalogPlan{
		FileCatalogSelection: input.FileCatalogSelection,
		limit:                limit,
		filters:              []string{root, input.Path, input.Glob, strconv.FormatBool(input.IncludeIgnored)},
	}
	if input.NameQuery != nil {
		query := *input.NameQuery
		if len(query) > maxNameQueryBytes {
			return FileCatalogPlan{}, ErrInvalidFileNameQuery
		}
		plan.search = &fileNameSearch{exact: query, query: []rune(strings.ToLower(query))}
		plan.filters = append(plan.filters, query)
	}
	anchor, err := pagination.Decode(input.Cursor, fileCatalogNamespace, plan.filters)
	if err != nil {
		return FileCatalogPlan{}, fmt.Errorf("%w: %w", ErrPageCursor, err)
	}
	if len(anchor) != 0 {
		if len(anchor) != 1 || anchor[0] == "" {
			return FileCatalogPlan{}, ErrPageCursor
		}
		// A deleted path still determines its order without a filesystem lookup.
		key, matches := plan.key(anchor[0])
		if !matches {
			return FileCatalogPlan{}, ErrPageCursor
		}
		plan.after = &key
	}
	return plan, nil
}

func (p FileCatalogPlan) ReadPage(ctx context.Context, paths []string, inspect func(string) (FileEntry, bool, error)) (FilePage, error) {
	keys := make([]fileCatalogKey, 0, len(paths))
	for _, candidate := range paths {
		if err := context.Cause(ctx); err != nil {
			return FilePage{}, err
		}
		key, matches := p.key(candidate)
		if matches && (p.after == nil || compareFileCatalogKeys(key, *p.after) > 0) {
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, compareFileCatalogKeys)
	page := FilePage{Entries: make([]FileEntry, 0, min(p.limit, len(keys)))}
	var consumed string
	for _, key := range keys {
		if err := context.Cause(ctx); err != nil {
			return FilePage{}, err
		}
		entry, exists, err := inspect(key.path)
		if err != nil {
			return FilePage{}, err
		}
		include := exists && (p.search == nil || entry.Kind == FileEntryFile)
		if include && len(page.Entries) == p.limit {
			next, err := pagination.Encode(fileCatalogNamespace, p.filters, []string{consumed})
			if err != nil {
				return FilePage{}, fmt.Errorf("%w: %w", ErrPageCursor, err)
			}
			page.NextCursor = next
			break
		}
		consumed = key.path
		page.ScannedEntries++
		if include {
			page.Entries = append(page.Entries, entry)
		} else {
			page.ExcludedEntries++
		}
	}
	return page, nil
}

func compareFileCatalogKeys(a, b fileCatalogKey) int {
	return cmp.Or(cmp.Compare(a.group, b.group), cmp.Compare(b.score, a.score),
		cmp.Compare(a.length, b.length), cmp.Compare(a.path, b.path))
}

func (p FileCatalogPlan) key(candidate string) (fileCatalogKey, bool) {
	if p.search == nil || len(p.search.query) == 0 {
		return fileCatalogKey{path: candidate}, true
	}
	const (
		exactMatch = iota
		baseNameMatch
		pathMatch
	)
	name := strings.ToLower(candidate)
	score := subsequenceScore(p.search.query, path.Base(name))
	group := baseNameMatch
	if score == 0 {
		group = pathMatch
		score = subsequenceScore(p.search.query, name)
	}
	if score == 0 {
		return fileCatalogKey{}, false
	}
	if candidate == p.search.exact {
		group = exactMatch
	}
	return fileCatalogKey{path: candidate, group: group, score: score, length: utf8.RuneCountInString(candidate)}, true
}

func subsequenceScore(query []rune, name string) int {
	var matched, score int
	boundary, adjacent := true, false
	for _, ch := range name {
		if ch == query[matched] {
			score++
			if adjacent {
				score += 3
			}
			if boundary {
				score += 2
			}
			matched++
			if matched == len(query) {
				return score
			}
			adjacent = true
		} else {
			adjacent = false
		}
		boundary = strings.ContainsRune("/._-", ch)
	}
	return 0
}
