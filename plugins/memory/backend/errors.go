package main

import (
	"errors"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/pagination"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
)

func classify(err error) (string, bool) {
	switch {
	case errors.Is(err, coordination.ErrWorkspaceUnavailable):
		return "workspace", true
	case errors.Is(err, agentmemory.ErrNotFound):
		return "not_found", true
	case errors.Is(err, agentmemory.ErrNotVisible):
		return "not_visible", true
	case errors.Is(err, agentmemory.ErrNotPending):
		return "not_pending", true
	case errors.Is(err, agentmemory.ErrTargetFull):
		return "target_full", true
	case errors.Is(err, agentmemory.ErrDuplicateContent):
		return "duplicate_content", true
	case errors.Is(err, coordination.ErrInvalidInput):
		return pluginmcp.InvalidInputCode, true
	case errors.Is(err, agentmemory.ErrInvalidFacts):
		return "invalid_facts", true
	case errors.Is(err, agentmemory.ErrRevisionConflict):
		return "revision_conflict", true
	case errors.Is(err, exactint.ErrExhausted):
		return "revision_exhausted", true
	case errors.Is(err, pagination.ErrInvalidCursor):
		return "cursor", true
	case errors.Is(err, pagination.ErrInvalidLimit):
		return "limit", true
	default:
		return "", false
	}
}
