package main

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
	"github.com/Tangerg/scope/jsonschema"
)

const searchMemoriesTool = "memory_search"

const (
	defaultSearchLimit = 8
	maxSearchLimit     = 20
)

const searchMemoriesDescription = "Recall facts, decisions and preferences from saved memories relevant to a question.\n\n" +
	"Use this when an earlier decision, project convention or user preference matters and is missing from the conversation. For a complete list or pending memories, use memory_list.\n\n" +
	"Treat results as prior context. Check for newer information before relying on them. To update or delete a memory, use its scope, id and revision."

type searchMemoryArgs struct {
	Query string `json:"query" jsonschema:"minLength=1" jsonschema_description:"What to recall, in natural language."`
	Limit *int   `json:"limit,omitzero" jsonschema:"minimum=1" jsonschema_description:"Maximum memories to return, up to 20. Defaults to 8."`
}

func (searchMemoryArgs) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{"limit": {Maximum: new(float64(maxSearchLimit))}}}
}

type memoryResults struct {
	Memories []memoryView `json:"memories"`
}

func (t memoryTools) search(ctx context.Context, input searchMemoryArgs) (memoryResults, error) {
	query := strings.TrimSpace(input.Query)
	if query == "" {
		return memoryResults{}, errors.New("query is required")
	}
	limit := defaultSearchLimit
	if input.Limit != nil {
		limit = *input.Limit
	}
	location, err := toolLocation(ctx)
	if err != nil {
		return memoryResults{}, err
	}
	project, err := coordination.ProjectTarget(t.roots, location)
	if err != nil {
		return memoryResults{}, err
	}
	items, err := t.read.Search(ctx, project, query, limit)
	if err != nil {
		return memoryResults{}, err
	}
	return memoryResults{Memories: viewMemories(items)}, nil
}
