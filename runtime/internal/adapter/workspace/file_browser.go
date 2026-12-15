package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/sdk/go/filesystem"

	"github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/tools/textread"
)

type FileBrowser struct{ Git git.Workspace }

func (b FileBrowser) ListCatalog(ctx context.Context, root string, plan workspaceapp.FileCatalogPlan) (_ workspaceapp.FilePage, err error) {
	scope, err := resolveFileSelection(root, plan.Path)
	if err != nil {
		return workspaceapp.FilePage{}, err
	}
	if !scope.directory {
		return workspaceapp.FilePage{}, fmt.Errorf("%w: %q is not a directory", workspaceapp.ErrInvalidFileListPath, plan.Path)
	}
	catalog, err := scope.openCatalog(ctx, b.Git, plan.Glob, plan.IncludeIgnored)
	if err != nil {
		return workspaceapp.FilePage{}, err
	}
	defer func() { err = errors.Join(err, catalog.scope.handle.Close()) }()
	return plan.ReadPage(ctx, catalog.paths, catalog.scope.inspect)
}

func openFailure(path string, err error) error {
	switch {
	case errors.Is(err, filesystem.ErrNotRegular):
		return fmt.Errorf("%w: %s: %w", workspaceapp.ErrUnsupportedFile, path, err)
	case errors.Is(err, filesystem.ErrFileTooLarge):
		return fmt.Errorf("%w: %s: %w", workspaceapp.ErrFileReadTooLarge, path, err)
	default:
		return err
	}
}

func scanFailure(path string, err error) error {
	if _, failed := errors.AsType[*textread.SourceError](err); failed {
		return fmt.Errorf("workspace: scan %s: %w", path, err)
	}
	switch {
	case errors.Is(err, textread.ErrInputTooLarge):
		return fmt.Errorf("%w: %s grew while reading: %w", workspaceapp.ErrFileReadTooLarge, path, err)
	case errors.Is(err, textread.ErrLineTooLarge):
		return fmt.Errorf("%w: %s line %d exceeds the %d MiB limit: %w",
			workspaceapp.ErrFileReadTooLarge, path, textread.LineNumber(err), workspaceapp.MaxFileReadLineBytes/filesystem.MiB, err)
	case errors.Is(err, textread.ErrInvalidText):
		return fmt.Errorf("%w: %s: %w", workspaceapp.ErrUnsupportedFile, path, err)
	default:
		return fmt.Errorf("workspace: scan %s: %w", path, err)
	}
}

func (FileBrowser) Read(ctx context.Context, root string, input workspaceapp.FileReadPlan) (_ workspaceapp.FileReadResult, err error) {
	if cause := frame.ContextError(ctx); cause != nil {
		return workspaceapp.FileReadResult{}, cause
	}
	path := input.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	canonicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return workspaceapp.FileReadResult{}, fmt.Errorf("workspace: resolve read root: %w", err)
	}
	rootHandle, err := os.OpenRoot(canonicalRoot)
	if err != nil {
		return workspaceapp.FileReadResult{}, fmt.Errorf("workspace: open read root: %w", err)
	}
	defer func() {
		err = errors.Join(err, rootHandle.Close())
	}()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return workspaceapp.FileReadResult{}, fmt.Errorf("workspace: resolve read file %q: %w", path, err)
	}
	relative, err := filepath.Rel(canonicalRoot, resolved)
	if err != nil {
		return workspaceapp.FileReadResult{}, fmt.Errorf("workspace: relativize read file %q: %w", path, err)
	}
	if !filepath.IsLocal(relative) {
		return workspaceapp.FileReadResult{}, workspaceapp.ErrPathOutsideRoot
	}
	file, opened, err := filesystem.OpenFileAt(
		rootHandle,
		relative,
		workspaceapp.MaxFileReadSourceBytes,
	)
	if err != nil {
		return workspaceapp.FileReadResult{}, openFailure(input.Path, err)
	}
	defer func() {
		err = errors.Join(err, file.Close())
	}()

	start, lines := 0, 0
	if input.StartLine > 0 {
		start = input.StartLine - 1
		if input.EndLine >= input.StartLine {
			lines = input.EndLine - input.StartLine + 1
		}
	}
	digest := sha256.New()
	source := io.TeeReader(file, digest)
	result, err := scanFileWindow(ctx, source, input, start, lines)
	err = errors.Join(err, frame.ContextError(ctx))
	if err != nil {
		return workspaceapp.FileReadResult{}, scanFailure(input.Path, err)
	}
	if err := filesystem.VerifyAtVersion(file, opened, rootHandle, relative); err != nil {
		return workspaceapp.FileReadResult{}, fmt.Errorf("workspace: verify %s after reading: %w", input.Path, err)
	}
	if input.StartLine > result.TotalLines {
		return workspaceapp.FileReadResult{}, workspaceapp.ErrInvalidFileRange
	}
	return workspaceapp.FileReadResult{
		Content: result.Content, TotalLines: result.TotalLines, StartLine: result.Offset,
		EndLine: result.Offset + result.Lines, Truncated: result.Truncated(),
		CanonicalPath: resolved, SHA256: hex.EncodeToString(digest.Sum(nil)),
	}, nil
}

func scanFileWindow(ctx context.Context, source io.Reader, input workspaceapp.FileReadPlan, start, lines int) (textread.Result, error) {
	if !input.FromEnd {
		return textread.Scan(ctx, source, textread.Options{
			InputBytes: workspaceapp.MaxFileReadSourceBytes, LineBytes: workspaceapp.MaxFileReadLineBytes,
			OutputBytes: input.MaxBytes, Offset: start, MaxLines: lines,
		})
	}

	var content bytes.Buffer
	result := textread.Result{Offset: start}
	err := textread.VisitLines(ctx, source, textread.Limits{
		InputBytes: workspaceapp.MaxFileReadSourceBytes, LineBytes: workspaceapp.MaxFileReadLineBytes,
	}, func(number int, line []byte) error {
		result.TotalLines = number
		if number <= start || (lines > 0 && number > start+lines) {
			return nil
		}
		if len(line) > input.MaxBytes {
			content.Reset()
			result.Offset, result.Lines = number-1, 0
			return nil
		}
		for result.Lines > 0 && content.Len()+1+len(line) > input.MaxBytes {
			if result.Lines == 1 {
				content.Reset()
			} else {
				content.Next(bytes.IndexByte(content.Bytes(), '\n') + 1)
			}
			result.Lines--
			result.Offset++
		}
		if result.Lines == 0 {
			result.Offset = number - 1
		} else {
			content.WriteByte('\n')
		}
		content.Write(line)
		result.Lines++
		return nil
	})
	if err != nil {
		return textread.Result{}, err
	}
	result.Content = content.String()
	return result, nil
}
