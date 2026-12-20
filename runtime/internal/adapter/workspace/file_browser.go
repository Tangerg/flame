package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/sdk/go/filesystem"

	"github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/tools/textread"
)

type FileBrowser struct{ Git git.Workspace }

// A directory grant permits filesystem reads only. Never run a repository's
// configured Git commands or follow its links to external metadata.
func (b FileBrowser) repository(ctx context.Context) git.Workspace {
	if operation.GrantFrom(ctx) != nil {
		return git.Workspace{}
	}
	return b.Git
}

func (b FileBrowser) ListCatalog(ctx context.Context, root session.Workspace, plan workspaceapp.FileCatalogPlan) (_ workspaceapp.FilePage, err error) {
	scope, err := resolveFileSelection(root, plan.Path)
	if err != nil {
		return workspaceapp.FilePage{}, err
	}
	if !scope.directory {
		return workspaceapp.FilePage{}, fmt.Errorf("%w: %q is not a directory", workspaceapp.ErrInvalidFileListPath, plan.Path)
	}
	catalog, err := scope.openCatalog(ctx, b.repository(ctx), "", plan.IncludeIgnored)
	if err != nil {
		return workspaceapp.FilePage{}, err
	}
	defer func() { err = errors.Join(err, catalog.scope.handle.Close()) }()
	return catalog.listEntries(ctx, b.repository(ctx), plan)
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

func (FileBrowser) Read(ctx context.Context, root session.Workspace, input workspaceapp.FileReadPlan) (_ workspaceapp.FileReadResult, err error) {
	if cause := frame.ContextError(ctx); cause != nil {
		return workspaceapp.FileReadResult{}, cause
	}
	canonicalRoot := root.Path()
	path := input.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(canonicalRoot, path)
	}
	rootHandle, err := openBoundRoot(root)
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
	if !filepath.IsLocal(relative) || insideGitMetadata(filepath.ToSlash(relative)) {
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

	name := filepath.ToSlash(relative)
	version := fileVersion(name, opened)
	if input.Version != "" && input.Version != version {
		return workspaceapp.FileReadResult{}, workspaceapp.ErrWorkspaceChanged
	}
	result := workspaceapp.FileReadResult{Path: name, Size: opened.Size(), Version: version}
	switch input.Mode {
	case workspaceapp.ReadRaw:
		result.Raw = make([]byte, opened.Size())
		if _, err := io.ReadFull(file, result.Raw); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return workspaceapp.FileReadResult{}, workspaceapp.ErrWorkspaceChanged
			}
			return workspaceapp.FileReadResult{}, err
		}
		result.End = opened.Size()
	case workspaceapp.ReadText:
		digest := sha256.New()
		err := scanFileWindow(ctx, io.TeeReader(file, digest), input, &result)
		if err != nil {
			return workspaceapp.FileReadResult{}, scanFailure(input.Path, err)
		}
		result.SHA256 = hex.EncodeToString(digest.Sum(nil))
	case workspaceapp.VerifyFile:
	default:
		return workspaceapp.FileReadResult{}, workspaceapp.ErrInvalidFileRange
	}
	if err := ctx.Err(); err != nil {
		return workspaceapp.FileReadResult{}, err
	}
	if err := filesystem.VerifyAtVersion(file, opened, rootHandle, relative); err != nil {
		return workspaceapp.FileReadResult{}, fmt.Errorf("workspace: verify %s after reading: %w", input.Path, err)
	}
	verified, err := filepath.EvalSymlinks(path)
	if err != nil || verified != resolved {
		return workspaceapp.FileReadResult{}, workspaceapp.ErrWorkspaceChanged
	}
	return result, nil
}

// The line visitor validates the complete source and removes delimiters.
// Keep original byte offsets and intermediate CRLF pairs for exact ranges.
func scanFileWindow(ctx context.Context, source io.Reader, input workspaceapp.FileReadPlan, out *workspaceapp.FileReadResult) error {
	var pending, window bytes.Buffer
	var offset int64
	var last int
	full := false
	limits := textread.Limits{InputBytes: workspaceapp.MaxFileReadSourceBytes, LineBytes: workspaceapp.MaxFileReadLineBytes}
	err := textread.VisitLines(ctx, io.TeeReader(source, &pending), limits, func(number int, line []byte) error {
		last = number
		n := bytes.IndexByte(pending.Bytes(), '\n') + 1
		if n == 0 {
			n = pending.Len()
		}
		raw := pending.Next(n)
		start := offset
		offset += int64(n)
		if number == 1 {
			raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
			start = offset - int64(len(raw))
		}
		if number < input.FirstLine || full {
			return nil
		}
		end := start + int64(len(line))
		if len(line) > input.MaxBytes {
			if input.FromEnd {
				window.Reset()
				out.FirstLine, out.LastLine = 0, 0
				out.Start, out.End = offset, offset
			} else {
				full = true
			}
			return nil
		}
		for out.FirstLine > 0 && (end-out.Start > int64(input.MaxBytes) || input.LineCount > 0 && number-out.FirstLine >= input.LineCount) {
			if !input.FromEnd {
				full = true
				return nil
			}
			skip := bytes.IndexByte(window.Bytes(), '\n') + 1
			if skip == 0 {
				return workspaceapp.ErrInvalidFileRange
			}
			window.Next(skip)
			out.Start += int64(skip)
			out.FirstLine++
		}
		if out.FirstLine == 0 {
			out.Start = start
			out.FirstLine = number
		}
		window.Write(raw)
		out.LastLine = number
		out.End = end
		return nil
	})
	if err != nil {
		return err
	}
	if input.FirstLine > last {
		return workspaceapp.ErrInvalidFileRange
	}
	out.Truncated = out.FirstLine != 1 || out.LastLine != last
	out.Content = string(window.Bytes()[:out.End-out.Start])
	return nil
}
