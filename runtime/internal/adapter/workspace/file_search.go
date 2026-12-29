package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path"
	"slices"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/filesystem"

	"github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/tools/textread"
)

func (g *workspaceGrep) wantsMore() bool {
	if g.remainingSource <= 0 {
		return false
	}
	return g.plan.ScanAll || g.collectMatches && len(g.result.Matches) < g.plan.Limit
}

func (b FileBrowser) Grep(ctx context.Context, root session.Workspace, input workspace.GrepPlan) (_ workspace.GrepResult, err error) {
	if cause := frame.ContextError(ctx); cause != nil {
		return workspace.GrepResult{}, cause
	}
	if input.Pattern == nil || input.Limit <= 0 || input.Limit > workspace.MaxGrepLimit {
		return workspace.GrepResult{}, workspace.ErrInvalidGrepQuery
	}
	scope, err := resolveFileSelection(root, input.Path)
	if err != nil {
		return workspace.GrepResult{}, err
	}
	catalog, err := scope.openCatalog(ctx, b.repository(ctx), "", input.IncludeIgnored)
	if err != nil {
		return workspace.GrepResult{}, err
	}
	defer func() { err = errors.Join(err, catalog.scope.directories.Close()) }()
	var entries map[string]workspace.FileEntry
	var revision string
	index := 0
	if position := input.Position; position != nil {
		if !scope.directory {
			return workspace.GrepResult{}, workspace.ErrNotDirectory
		}
		entries, revision, err = catalog.snapshot(ctx)
		if err != nil {
			return workspace.GrepResult{}, err
		}
		if position.Revision != "" && position.Revision != revision {
			return workspace.GrepResult{}, workspace.ErrWorkspaceChanged
		}
		index = position.Index
		if index > 0 && index >= len(catalog.paths) {
			return workspace.GrepResult{}, workspace.ErrPageCursor
		}
	} else {
		slices.Sort(catalog.paths)
	}
	search := workspaceGrep{
		entries:         entries,
		ctx:             ctx,
		scope:           catalog.scope,
		plan:            input,
		result:          workspace.GrepResult{Revision: revision, Matches: []workspace.GrepMatch{}, Coverage: workspace.GrepCoverage{RemainingPaths: len(catalog.paths) - index}},
		remainingSource: int64(workspace.MaxGrepSourceBytes),
		collectMatches:  true,
	}
	if position := input.Position; position == nil || position.Index == 0 && position.Line == 0 {
		// No later page has a path to report them for.
		search.result.Coverage.SkippedFiles = catalog.closed
	}
	for ; index < len(catalog.paths); index++ {
		if !search.wantsMore() {
			break
		}
		search.index = index
		consumed, err := search.scanPath(catalog.paths[index])
		if err != nil {
			return workspace.GrepResult{}, err
		}
		if !consumed {
			break
		}
		search.result.Coverage.RemainingPaths--
	}
	if cause := frame.ContextError(ctx); cause != nil {
		return workspace.GrepResult{}, cause
	}
	if input.Position != nil && index < len(catalog.paths) && search.result.Next == nil {
		search.result.Next = &workspace.SearchPosition{Index: index}
	}
	return search.result, nil
}

type workspaceGrep struct {
	entries         map[string]workspace.FileEntry
	index           int
	ctx             context.Context
	scope           fileSelection
	plan            workspace.GrepPlan
	result          workspace.GrepResult
	remainingSource int64
	retainedBytes   int
	collectMatches  bool
}

func (g *workspaceGrep) scanPath(logical string) (bool, error) {
	if cause := frame.ContextError(g.ctx); cause != nil {
		return false, cause
	}
	found, exists, err := g.scope.find(logical)
	if errors.Is(err, fs.ErrPermission) {
		g.result.Coverage.SkippedFiles++
		return true, nil
	}
	if err != nil {
		return false, err
	}
	var current workspace.FileEntry
	if exists {
		current, exists = found.entry(logical)
	}
	entry := g.entries[logical]
	if g.plan.Position != nil && entry.Version != current.Version {
		return false, workspace.ErrWorkspaceChanged
	}
	if !exists {
		return true, nil
	}
	name, info := found.path, found.info
	if g.plan.Names {
		g.result.Coverage.ScannedFiles++
		if g.plan.Pattern.MatchString(path.Base(logical)) {
			if len(g.result.Matches) < g.plan.Limit {
				g.result.Matches = append(g.result.Matches, workspace.GrepMatch{Path: logical, Text: path.Base(logical), Version: entry.Version})
			} else if g.result.Next == nil {
				g.result.Next = &workspace.SearchPosition{Index: g.index}
			}
		}
		return true, nil
	}
	if !info.Mode().IsRegular() || info.Size() > workspace.MaxGrepFileBytes {
		g.result.Coverage.SkippedFiles++
		return true, nil
	}
	if info.Size() > g.remainingSource {
		return false, nil
	}
	file, err := filesystem.In(found.directory, found.name()).Expect(info).Open(workspace.MaxGrepFileBytes)
	if errors.Is(err, fs.ErrPermission) {
		g.result.Coverage.SkippedFiles++
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("workspace: open search file %q: %w", name, err)
	}
	matchLimit, resultBytes := g.retentionBudget()
	after := 0
	if position := g.plan.Position; position != nil && g.index == position.Index {
		after = position.Line
	}
	fileResult, scanErr := grepFile(
		g.ctx,
		file,
		name,
		g.plan, after,
		min(workspace.MaxGrepFileBytes, g.remainingSource),
		matchLimit,
		resultBytes,
	)
	verifyErr := file.Verify()
	if verifyErr != nil {
		verifyErr = fmt.Errorf("workspace: verify search file %q after reading: %w", name, verifyErr)
	}
	closeErr := file.Close()
	if closeErr != nil {
		closeErr = fmt.Errorf("workspace: close search file %q: %w", name, closeErr)
	}
	g.remainingSource -= fileResult.sourceBytes
	g.result.Coverage.SourceBytes += fileResult.sourceBytes
	var capacityErr error
	if g.remainingSource < 0 {
		capacityErr = workspace.ErrGrepResultTooLarge
	}
	if err := errors.Join(scanErr, capacityErr, verifyErr, closeErr, frame.ContextError(g.ctx)); err != nil {
		return false, err
	}
	for i := range fileResult.matches {
		fileResult.matches[i].Version = entry.Version
	}
	return true, g.merge(fileResult)
}

func (g *workspaceGrep) retentionBudget() (int, int) {
	if !g.collectMatches {
		return 0, 0
	}
	return g.plan.Limit - len(g.result.Matches),
		workspace.MaxGrepResultBytes - g.retainedBytes
}

func (g *workspaceGrep) merge(fileResult grepFileResult) error {
	if fileResult.skipped {
		g.result.Coverage.SkippedFiles++
		return nil
	}
	g.result.Coverage.ScannedFiles++
	if fileResult.total > math.MaxInt-g.result.Total {
		return workspace.ErrGrepResultTooLarge
	}
	g.result.Total += fileResult.total
	g.result.Matches = append(g.result.Matches, fileResult.matches...)
	g.retainedBytes += fileResult.materialBytes
	if fileResult.exhausted {
		if g.plan.Position != nil && g.result.Next == nil {
			g.result.Next = &workspace.SearchPosition{Index: g.index, Line: fileResult.nextLine - 1}
		}
		g.collectMatches = false
	}
	return nil
}

type grepFileResult struct {
	nextLine      int
	matches       []workspace.GrepMatch
	total         int
	materialBytes int
	exhausted     bool
	sourceBytes   int64
	skipped       bool
}

func grepFile(
	ctx context.Context,
	reader io.Reader,
	name string,
	input workspace.GrepPlan,
	after int,
	inputBytes int64,
	matchLimit int,
	resultBytes int,
) (grepFileResult, error) {
	result := grepFileResult{matches: []workspace.GrepMatch{}}
	counter := &searchByteCounter{reader: reader}
	err := textread.VisitLines(ctx, counter, textread.Limits{
		InputBytes: inputBytes,
		LineBytes:  workspace.MaxGrepLineBytes,
	}, func(number int, line []byte) error {
		if number <= after {
			return nil
		}
		hit := input.Pattern.FindIndex(line)
		if hit == nil {
			return nil
		}
		result.total++
		if result.exhausted {
			return nil
		}
		rowBytes := len(name) + len(line)
		if len(result.matches) >= matchLimit || rowBytes > resultBytes-result.materialBytes {
			result.nextLine = number
			result.exhausted = true
			return nil
		}
		column := utf8.RuneCount(line[:hit[0]]) + 1
		result.matches = append(result.matches, workspace.GrepMatch{
			StartColumn: column, EndColumn: column + utf8.RuneCount(line[hit[0]:hit[1]]),
			Path: name, LineNumber: number, Text: string(line),
		})
		result.materialBytes += rowBytes
		return nil
	})
	result.sourceBytes = counter.bytes
	if errors.Is(err, textread.ErrInputTooLarge) {
		err = errors.Join(workspace.ErrGrepResultTooLarge, err)
	}
	if canceled := frame.ContextError(ctx); canceled != nil {
		return result, fmt.Errorf("workspace: scan search file %q: %w", name, errors.Join(err, canceled))
	}
	if err != nil {
		_, failed := errors.AsType[*textread.SourceError](err)
		if !failed && (errors.Is(err, textread.ErrInvalidText) || errors.Is(err, textread.ErrLineTooLarge)) {
			return grepFileResult{sourceBytes: result.sourceBytes, skipped: true}, nil
		}
		return result, fmt.Errorf("workspace: scan search file %q: %w", name, err)
	}
	return result, nil
}

type searchByteCounter struct {
	reader io.Reader
	bytes  int64
}

func (s *searchByteCounter) Read(buffer []byte) (int, error) {
	read, err := s.reader.Read(buffer)
	s.bytes += int64(read)
	return read, err
}
