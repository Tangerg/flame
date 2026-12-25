package delivery

import (
	"errors"
	"io/fs"
	"syscall"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func wireWorkspaceError(err error) error {
	if wired, ok := workspaceFailure(err); ok {
		return wired
	}
	return err
}

func workspaceFailure(err error) (error, bool) {
	switch {
	case err == nil:
		return nil, false
	case errors.Is(err, workspaceapp.ErrPromptSourceTooLarge):
		return protocol.NewFailure(protocol.ErrPromptSourceTooLarge, "AGENTS.md instructions exceed the supported document or complete guidance budget; shorten the source documents before retrying", err), true
	case errors.Is(err, workspaceapp.ErrCWDUnavailable):
		return protocol.NewFailure(protocol.ErrWorkspaceUnavailable, folderProblem(err), err), true
	case errors.Is(err, workspaceapp.ErrPathOutsideRoot):
		return protocol.ErrPathForbidden, true
	case errors.Is(err, workspaceapp.ErrPageCursor):
		return protocol.ErrCursorInvalid, true
	case errors.Is(err, workspaceapp.ErrUnsupportedFile), errors.Is(err, workspaceapp.ErrNotRegularFile):
		return protocol.NewFailure(protocol.ErrMediaUnsupported, err.Error(), err), true
	case errors.Is(err, workspaceapp.ErrWorkspaceChanged):
		return protocol.ErrWorkspaceChanged, true
	case errors.Is(err, workspaceapp.ErrVCSBaseUnknown):
		return protocol.NewFailure(protocol.ErrVcsUnavailable, "git could not find a base commit for this comparison", err), true
	case errors.Is(err, tool.ErrInvalidArguments),
		errors.Is(err, workspaceapp.ErrPathRequired),
		errors.Is(err, workspaceapp.ErrWatchLimit),
		errors.Is(err, workspaceapp.ErrInvalidFileRange),
		errors.Is(err, workspaceapp.ErrFileReadTooLarge),
		errors.Is(err, workspaceapp.ErrNotDirectory),
		errors.Is(err, workspaceapp.ErrInvalidFileGlob),
		errors.Is(err, workspaceapp.ErrInvalidFileNameQuery),
		errors.Is(err, workspaceapp.ErrInvalidGrepQuery),
		errors.Is(err, workspaceapp.ErrGrepResultTooLarge),
		errors.Is(err, workspaceapp.ErrInvalidFileReadLimit),
		errors.Is(err, workspaceapp.ErrFileListTooLarge),
		errors.Is(err, workspaceapp.ErrVCSResultTooLarge),
		errors.Is(err, workspaceapp.ErrVCSUnpatchablePath):
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err), true
	case errors.Is(err, workspaceapp.ErrVCSUnavailable):
		return protocol.ErrVcsUnavailable, true
	default:
		return nil, false
	}
}

// folderProblem leaves out the path, which a restricted client must not see.
func folderProblem(err error) string {
	switch {
	case errors.Is(err, workspaceapp.ErrCWDReplaced):
		return "another folder has taken its place"
	case errors.Is(err, fs.ErrNotExist):
		return "the folder does not exist"
	case errors.Is(err, filesystem.ErrNotDirectory), errors.Is(err, syscall.ENOTDIR):
		return "it is not a folder"
	case errors.Is(err, fs.ErrPermission):
		return "permission denied"
	default:
		return "the folder cannot be opened"
	}
}

// The same missing or replaced root invalidates different claims. Only
// classify a failed address check, never an unrelated storage or I/O error.
func workspaceTargetError(err, unavailable error) error {
	switch {
	case errors.Is(err, workspaceapp.ErrCWDUnavailable):
		return protocol.NewFailure(unavailable, folderProblem(err))
	case errors.Is(err, workspaceapp.ErrPathOutsideRoot):
		return unavailable
	default:
		return err
	}
}
