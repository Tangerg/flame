package main

import (
	"errors"

	"github.com/Tangerg/flame/plugins/modelrouter/internal/routing"
)

func classify(err error) (string, bool) {
	switch {
	case errors.Is(err, routing.ErrInvalidPolicy):
		return "invalid_policy", true
	case errors.Is(err, routing.ErrRevisionConflict):
		return "revision_conflict", true
	case errors.Is(err, routing.ErrRevisionLimit):
		return "revision_limit", true
	default:
		return "", false
	}
}
