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
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/repository"
	frame "github.com/Tangerg/frame/sdk/go"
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

func (b FileBrowser) ListCatalog(ctx context.Context, root session.Workspace, plan workspace.FileCatalogPlan) (_ workspace.FilePage, err error) {
	scope, err := resolveFileSelection(root, plan.Path)
	if err != nil {
		return workspace.FilePage{}, err
	}
	if !scope.directory {
		return workspace.FilePage{}, workspace.ErrNotDirectory
	}
	catalog, err := scope.openCatalog(ctx, b.repository(ctx), "", plan.IncludeIgnored)
	if err != nil {
		return workspace.FilePage{}, err
	}
	defer func() { err = errors.Join(err, catalog.scope.directories.Close()) }()
	return catalog.listEntries(ctx, b.repository(ctx), plan)
}

func openFailure(err error) error {
	switch {
	case errors.Is(err, filesystem.ErrNotRegular):
		return workspace.ErrNotRegularFile
	case errors.Is(err, filesystem.ErrFileTooLarge):
		return workspace.ErrFileReadTooLarge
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
		return workspace.ErrFileReadTooLarge
	case errors.Is(err, textread.ErrLineTooLarge):
		return fmt.Errorf("%w: line %d is longer than %d MiB",
			workspace.ErrFileReadTooLarge, textread.LineNumber(err), workspace.MaxFileReadLineBytes/filesystem.MiB)
	case errors.Is(err, textread.ErrInvalidText):
		return workspace.ErrUnsupportedFile
	case errors.Is(err, workspace.ErrInvalidFileRange):
		return workspace.ErrInvalidFileRange
	default:
		return fmt.Errorf("workspace: scan %s: %w", path, err)
	}
}

func (FileBrowser) Read(ctx context.Context, root session.Workspace, input workspace.FileReadPlan) (_ workspace.FileReadResult, err error) {
	if cause := frame.ContextError(ctx); cause != nil {
		return workspace.FileReadResult{}, cause
	}
	rootHandle, err := openBoundRoot(root)
	if err != nil {
		return workspace.FileReadResult{}, fmt.Errorf("workspace: open read root: %w", err)
	}
	defer func() {
		err = errors.Join(err, rootHandle.Close())
	}()
	selected, err := filesystem.ResolveInside(root.Path(), input.Path)
	if errors.Is(err, filesystem.ErrOutside) || repository.InMetadata(selected.Relative) {
		return workspace.FileReadResult{}, workspace.ErrPathOutsideRoot
	}
	if err != nil {
		return workspace.FileReadResult{}, fmt.Errorf("workspace: resolve read file %q: %w", input.Path, err)
	}
	file, err := filesystem.In(rootHandle, selected.Relative).Open(workspace.MaxFileReadSourceBytes)
	if err != nil {
		return workspace.FileReadResult{}, openFailure(err)
	}
	defer func() {
		err = errors.Join(err, file.Close())
	}()

	name := filepath.ToSlash(selected.Relative)
	version := fileVersion(name, file.Info())
	if input.Version != "" && input.Version != version {
		return workspace.FileReadResult{}, workspace.ErrChanged
	}
	result := workspace.FileReadResult{Path: name, Size: file.Info().Size(), Version: version}
	switch input.Mode {
	case workspace.ReadRaw:
		if result.Raw, err = file.ReadAll(ctx); err != nil {
			return workspace.FileReadResult{}, fmt.Errorf("workspace: read %s: %w", input.Path, err)
		}
		result.End = int64(len(result.Raw))
	case workspace.ReadText:
		digest := sha256.New()
		err := scanFileWindow(ctx, io.TeeReader(file, digest), input, &result)
		if err != nil {
			return workspace.FileReadResult{}, scanFailure(input.Path, err)
		}
		result.SHA256 = hex.EncodeToString(digest.Sum(nil))
	case workspace.VerifyFile:
	default:
		return workspace.FileReadResult{}, workspace.ErrInvalidFileRange
	}
	if err := ctx.Err(); err != nil {
		return workspace.FileReadResult{}, err
	}
	if err := file.Verify(); err != nil {
		return workspace.FileReadResult{}, fmt.Errorf("workspace: verify %s after reading: %w", input.Path, err)
	}
	if current, err := filesystem.ResolveInside(root.Path(), input.Path); err != nil || current != selected {
		return workspace.FileReadResult{}, workspace.ErrChanged
	}
	return result, nil
}

// The line visitor validates the complete source and removes delimiters.
// Keep original byte offsets and intermediate CRLF pairs for exact ranges.
func scanFileWindow(ctx context.Context, source io.Reader, input workspace.FileReadPlan, out *workspace.FileReadResult) error {
	firstLine := input.FirstLine
	if input.FocusLine > 0 && out.Size <= int64(input.MaxBytes) {
		firstLine = 1
	}
	var pending, window bytes.Buffer
	var offset int64
	var last int
	full := false
	limits := textread.Limits{InputBytes: workspace.MaxFileReadSourceBytes, LineBytes: workspace.MaxFileReadLineBytes}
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
		if number < firstLine || full {
			return nil
		}
		// A focused window rolls like a tail until the requested line is
		// present. No later line may displace it.
		rolling := input.FromEnd || number <= input.FocusLine
		end := start + int64(len(line))
		if len(line) > input.MaxBytes {
			if !rolling {
				full = true
				return nil
			}
			window.Reset()
			out.FirstLine, out.LastLine = 0, 0
			at := offset
			if number == input.FocusLine {
				at = start
				full = true
			}
			out.Start, out.End = at, at
			return nil
		}
		for out.FirstLine > 0 && (end-out.Start > int64(input.MaxBytes) || input.LineCount > 0 && number-out.FirstLine >= input.LineCount) {
			if !rolling {
				full = true
				return nil
			}
			skip := bytes.IndexByte(window.Bytes(), '\n') + 1
			if skip == 0 {
				return workspace.ErrInvalidFileRange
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
	if max(input.FirstLine, input.FocusLine) > last {
		return workspace.ErrInvalidFileRange
	}
	out.Truncated = out.FirstLine != 1 || out.LastLine != last
	out.Content = string(window.Bytes()[:out.End-out.Start])
	return nil
}
