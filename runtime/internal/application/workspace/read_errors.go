package workspace

import "errors"

// A client shows what a refused file request says.
var (
	ErrFileListTooLarge     = errors.New("the folder has too many files to list")
	ErrNotDirectory         = errors.New("it is not a folder")
	ErrInvalidFileNameQuery = errors.New("the name to search for is too long")
	ErrInvalidFileGlob      = errors.New("the file pattern is not valid")
	ErrPageCursor           = errors.New("workspace: page cursor invalid")
	ErrVCSUnavailable       = errors.New("workspace: VCS unavailable")
	ErrVCSBaseUnknown       = errors.New("workspace: VCS base unknown")
	ErrVCSResultTooLarge    = errors.New("the workspace comparison is too large")
	ErrVCSUnpatchablePath   = errors.New("workspace: a selected path cannot be included in the diff")
)
