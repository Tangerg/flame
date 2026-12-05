package main

import (
	"errors"

	"github.com/Tangerg/flame/plugins/sandbox/internal/sandbox"
	processsandbox "github.com/Tangerg/flame/sdk/go/sandbox"
)

func classify(err error) (string, bool) {
	if errors.Is(err, processsandbox.ErrUnavailable) {
		return "sandbox_unavailable", true
	}
	switch {
	case errors.Is(err, sandbox.ErrInvalidProgram):
		return "invalid_program", true
	default:
		return "", false
	}
}
