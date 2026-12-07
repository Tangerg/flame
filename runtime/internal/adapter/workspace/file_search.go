package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"slices"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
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

func (b FileBrowser) Grep(ctx context.Context, root string, input workspaceapp.GrepPlan) (_ workspaceapp.GrepResult, err error) {
	if cause := frame.ContextError(ctx); cause != nil {
		return workspaceapp.GrepResult{}, cause
	}
	if input.Pattern == nil || input.Limit <= 0 || input.Limit > workspaceapp.MaxGrepLimit {
		return workspaceapp.GrepResult{}, workspaceapp.ErrInvalidGrepQuery
	}
	scope, err := resolveFileSelection(root, input.Path)
	if err != nil {
		return workspaceapp.GrepResult{}, err
	}
	catalog, err := scope.openCatalog(ctx, b.Git, "", false)
	if err != nil {
		if errors.Is(err, workspaceapp.ErrFileListTooLarge) {
			return workspaceapp.GrepResult{}, errors.Join(workspaceapp.ErrGrepResultTooLarge, err)
		}
		return workspaceapp.GrepResult{}, err
	}
	defer func() { err = errors.Join(err, catalog.scope.handle.Close()) }()
	slices.Sort(catalog.paths)
	search := workspaceGrep{
		ctx:             ctx,
		scope:           catalog.scope,
		plan:            input,
		result:          workspaceapp.GrepResult{Matches: []workspaceapp.GrepMatch{}, Coverage: workspaceapp.GrepCoverage{RemainingPaths: len(catalog.paths)}},
		remainingSource: int64(workspaceapp.MaxGrepSourceBytes),
		collectMatches:  true,
	}
	for _, path := range catalog.paths {
		if !search.wantsMore() {
			break
		}
		consumed, err := search.scanPath(path)
		if err != nil {
			return workspaceapp.GrepResult{}, err
		}
		if !consumed {
			break
		}
		search.result.Coverage.RemainingPaths--
	}
	if cause := frame.ContextError(ctx); cause != nil {
		return workspaceapp.GrepResult{}, cause
	}
	return search.result, nil
}

type workspaceGrep struct {
	ctx             context.Context
	scope           fileSelection
	plan            workspaceapp.GrepPlan
	result          workspaceapp.GrepResult
	remainingSource int64
	retainedBytes   int
	collectMatches  bool
}

func (search *workspaceGrep) scanPath(logical string) (bool, error) {
	if cause := frame.ContextError(search.ctx); cause != nil {
		return false, cause
	}
	path, info, err := search.scope.lstat(logical)
	if err != nil {
		return false, err
	}
	if info == nil {
		return true, nil
	}
	if !info.Mode().IsRegular() || info.Size() > workspaceapp.MaxGrepFileBytes {
		search.result.Coverage.SkippedFiles++
		return true, nil
	}
	if info.Size() > search.remainingSource {
		return false, nil
	}
	name := filepath.FromSlash(path)
	file, opened, err := filesystem.OpenFileAtExpected(search.scope.handle, name, info, workspaceapp.MaxGrepFileBytes)
	if err != nil {
		return false, fmt.Errorf("workspace: open search file %q: %w", path, err)
	}
	matchLimit, resultBytes := search.retentionBudget()
	fileResult, scanErr := grepFile(
		search.ctx,
		file,
		path,
		search.plan,
		min(workspaceapp.MaxGrepFileBytes, search.remainingSource),
		matchLimit,
		resultBytes,
	)
	verifyErr := filesystem.VerifyAtVersion(file, opened, search.scope.handle, name)
	if verifyErr != nil {
		verifyErr = fmt.Errorf("workspace: verify search file %q after reading: %w", path, verifyErr)
	}
	closeErr := file.Close()
	if closeErr != nil {
		closeErr = fmt.Errorf("workspace: close search file %q: %w", path, closeErr)
	}
	search.remainingSource -= fileResult.sourceBytes
	search.result.Coverage.SourceBytes += fileResult.sourceBytes
	var capacityErr error
	if search.remainingSource < 0 {
		capacityErr = workspaceapp.ErrGrepResultTooLarge
	}
	if err := errors.Join(scanErr, capacityErr, verifyErr, closeErr, frame.ContextError(search.ctx)); err != nil {
		return false, err
	}
	return true, search.merge(fileResult)
}

func (search *workspaceGrep) retentionBudget() (int, int) {
	if !search.collectMatches {
		return 0, 0
	}
	return search.plan.Limit - len(search.result.Matches),
		workspaceapp.MaxGrepResultBytes - search.retainedBytes
}

func (search *workspaceGrep) merge(fileResult grepFileResult) error {
	if fileResult.skipped {
		search.result.Coverage.SkippedFiles++
		return nil
	}
	search.result.Coverage.ScannedFiles++
	if fileResult.total > math.MaxInt-search.result.Total {
		return workspaceapp.ErrGrepResultTooLarge
	}
	search.result.Total += fileResult.total
	search.result.Matches = append(search.result.Matches, fileResult.matches...)
	search.retainedBytes += fileResult.materialBytes
	if fileResult.exhausted {
		search.collectMatches = false
	}
	return nil
}

type grepFileResult struct {
	matches       []workspaceapp.GrepMatch
	total         int
	materialBytes int
	exhausted     bool
	sourceBytes   int64
	skipped       bool
}

func grepFile(
	ctx context.Context,
	reader io.Reader,
	path string,
	input workspaceapp.GrepPlan,
	inputBytes int64,
	matchLimit int,
	resultBytes int,
) (grepFileResult, error) {
	result := grepFileResult{matches: []workspaceapp.GrepMatch{}}
	counter := &fileScanInput{reader: reader}
	err := textread.VisitLines(ctx, counter, textread.Limits{
		InputBytes: inputBytes,
		LineBytes:  workspaceapp.MaxGrepLineBytes,
	}, func(number int, line []byte) error {
		if !input.Pattern.Match(line) {
			return nil
		}
		result.total++
		if result.exhausted {
			return nil
		}
		rowBytes := len(path) + len(line)
		if len(result.matches) >= matchLimit || rowBytes > resultBytes-result.materialBytes {
			result.exhausted = true
			return nil
		}
		result.matches = append(result.matches, workspaceapp.GrepMatch{
			Path: path, LineNumber: number, Text: string(line),
		})
		result.materialBytes += rowBytes
		return nil
	})
	result.sourceBytes = counter.bytes
	if errors.Is(err, textread.ErrInputTooLarge) {
		err = errors.Join(workspaceapp.ErrGrepResultTooLarge, err)
	}
	if inputErr := errors.Join(counter.readErr, frame.ContextError(ctx)); inputErr != nil {
		return result, fmt.Errorf("workspace: scan search file %q: %w", path, errors.Join(err, inputErr))
	}
	switch {
	case errors.Is(err, textread.ErrInvalidText), errors.Is(err, textread.ErrLineTooLarge):
		// Exclude the entire file only after ruling out input failure: the
		// parser may diagnose buffered text before reaching a reader error.
		return grepFileResult{sourceBytes: counter.bytes, skipped: true}, nil
	case err != nil:
		return result, fmt.Errorf("workspace: scan search file %q: %w", path, err)
	}
	return result, nil
}

type fileScanInput struct {
	reader  io.Reader
	bytes   int64
	readErr error
}

func (s *fileScanInput) Read(buffer []byte) (int, error) {
	read, err := s.reader.Read(buffer)
	s.bytes += int64(read)
	if err != nil && err != io.EOF {
		s.readErr = errors.Join(s.readErr, err)
	}
	return read, err
}
