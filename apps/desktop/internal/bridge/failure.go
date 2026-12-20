package bridge

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
)

//flame:enum
type FailureCode string

const (
	HostUnavailable    FailureCode = "host_unavailable"
	InvalidArgs        FailureCode = "invalid_args"
	HostFailed         FailureCode = "host_failed"
	RuntimeUnavailable FailureCode = "runtime_unavailable"
	PathUnavailable    FailureCode = "path_unavailable"
	LaunchDenied       FailureCode = "launch_denied"
	SaveBusy           FailureCode = "save_busy"
	SaveMissing        FailureCode = "save_missing"
	OffsetInvalid      FailureCode = "offset_invalid"
	ChunkTooLarge      FailureCode = "chunk_too_large"
	SizeMismatch       FailureCode = "size_mismatch"
	NotificationDenied FailureCode = "notification_denied"
	PreviewUnavailable FailureCode = "preview_unavailable"
	PreviewMissing     FailureCode = "preview_missing"
	NavigationDenied   FailureCode = "navigation_denied"
)

type DesktopFailure struct {
	Code    FailureCode `json:"code"`
	Message string      `json:"message"`
	cause   error
}

func Reject(code FailureCode, cause error) error {
	return &DesktopFailure{Code: code, Message: cause.Error(), cause: cause}
}

func (e *DesktopFailure) Error() string { return e.Message }
func (e *DesktopFailure) Unwrap() error { return e.cause }

// Wails transports one JSON cause per returned error. Preserve outer context
// and cleanup failures without exposing native error objects to the renderer.
func MarshalError(err error) []byte {
	failure := DesktopFailure{Code: HostFailed, Message: err.Error()}
	if known, ok := errors.AsType[*DesktopFailure](err); ok {
		failure.Code = known.Code
	}
	data, encodingErr := json.Marshal(failure, jsontext.AllowInvalidUTF8(true))
	if encodingErr != nil {
		panic(encodingErr)
	}
	return data
}
