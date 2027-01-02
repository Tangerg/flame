package delivery

import (
	"errors"
	"io/fs"
	"syscall"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func wireWorkspaceError(err error) error {
	if unusable, known := workspaceFailure(err); known {
		return unusable
	}
	return err
}

func workspaceFailure(err error) (protocol.Failure, bool) {
	switch {
	case err == nil:
		return nil, false
	case errors.Is(err, workspace.ErrCWDUnavailable):
		return protocol.NewFailure(protocol.ErrWorkspaceUnavailable, folderProblem(err), err), true
	case errors.Is(err, workspace.ErrPathOutsideRoot):
		return protocol.NewFailure(protocol.ErrPathForbidden, ""), true
	case errors.Is(err, workspace.ErrPageCursor):
		return protocol.NewFailure(protocol.ErrCursorInvalid, ""), true
	case errors.Is(err, workspace.ErrUnsupportedFile), errors.Is(err, workspace.ErrNotRegularFile):
		return protocol.NewFailure(protocol.ErrMediaUnsupported, err.Error(), err), true
	case errors.Is(err, workspace.ErrChanged):
		return protocol.NewFailure(protocol.ErrWorkspaceChanged, ""), true
	case errors.Is(err, workspace.ErrVCSBaseUnknown):
		return protocol.NewFailure(protocol.ErrVcsUnavailable, "git could not find a base commit for this comparison", err), true
	case errors.Is(err, workspace.ErrVCSResultTooLarge):
		return protocol.NewFailure(protocol.ErrInvalidParams, workspace.ErrVCSResultTooLarge.Error(), err), true
	case errors.Is(err, tool.ErrInvalidArguments),
		errors.Is(err, workspace.ErrPathRequired),
		errors.Is(err, workspace.ErrWatchLimit),
		errors.Is(err, workspace.ErrInvalidFileRange),
		errors.Is(err, workspace.ErrFileReadTooLarge),
		errors.Is(err, workspace.ErrNotDirectory),
		errors.Is(err, workspace.ErrInvalidFileGlob),
		errors.Is(err, workspace.ErrInvalidFileNameQuery),
		errors.Is(err, workspace.ErrInvalidGrepQuery),
		errors.Is(err, workspace.ErrGrepResultTooLarge),
		errors.Is(err, workspace.ErrInvalidFileReadLimit),
		errors.Is(err, workspace.ErrFileListTooLarge),
		errors.Is(err, workspace.ErrVCSUnpatchablePath):
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err), true
	case errors.Is(err, workspace.ErrVCSUnavailable):
		return protocol.NewFailure(protocol.ErrVcsUnavailable, ""), true
	default:
		return nil, false
	}
}

// folderProblem leaves out the path, which a restricted client must not see.
func folderProblem(err error) string {
	switch {
	case errors.Is(err, workspace.ErrCWDReplaced):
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
func wireWorkspaceTargetError(err, unavailable error) error {
	switch {
	case errors.Is(err, workspace.ErrCWDUnavailable):
		return protocol.NewFailure(unavailable, folderProblem(err))
	case errors.Is(err, workspace.ErrPathOutsideRoot):
		return unavailable
	default:
		return err
	}
}
