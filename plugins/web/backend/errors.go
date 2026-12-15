package main

import (
	"errors"

	"github.com/Tangerg/flame/plugins/web/internal/capture"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/scope/tools/web"
)

type invalidRequest struct {
	operation string
	cause     error
}

func (e *invalidRequest) Error() string { return "web: invalid " + e.operation + " request" }
func (e *invalidRequest) Unwrap() error { return e.cause }

func classify(err error) (string, bool) {
	if errors.Is(err, errStoredSnapshot) {
		return "", false
	}
	if _, invalid := errors.AsType[*invalidRequest](err); invalid {
		return pluginsdk.InvalidInputCode, true
	}
	switch {
	case errors.Is(err, capture.ErrDocument):
		return "invalid_document", true
	case errors.Is(err, capture.ErrRange):
		return "invalid_page_range", true
	case errors.Is(err, capture.ErrNotFound):
		return "snapshot_not_found", true
	case errors.Is(err, web.ErrUnsupportedFilter), errors.Is(err, web.ErrUnsupportedFormat):
		return "unsupported_request", true
	default:
		return "", false
	}
}
