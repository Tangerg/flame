package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/scope/jsonschema"

	toolcontract "github.com/Tangerg/scope/core/tool"

	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
)

const (
	agentMemorySearchDefaultLimit = 8
	agentMemorySearchMaxLimit     = 20
)

const agentMemorySearchDescription = "Search saved memories for facts, decisions and preferences relevant to a question.\n\n" +
	"Memories are notes kept across sessions: facts and conventions for the current project, and preferences the user shares across projects. Search when earlier decisions, conventions or preferences may matter and they are not already in the conversation. Use memory_list to page through every memory, including ones waiting for review. Use grep to search source code.\n\n" +
	"Results are ranked by relevance. Each memory includes the id, scope and revision that memory_update and memory_delete need."

type agentMemorySearchRequest struct {
	Query string `json:"query" jsonschema:"minLength=1" jsonschema_description:"What to recall in natural language, such as a topic, decision, convention or preference."`
	Limit *int   `json:"limit,omitzero" jsonschema:"minimum=1" jsonschema_description:"Maximum number of memories to return, up to 20. Defaults to 8."`
}

func (a agentMemorySearchRequest) normalized() (query string, limit int, err error) {
	query = strings.TrimSpace(a.Query)
	if query == "" {
		return "", 0, errors.New("query is required")
	}
	limit = agentMemorySearchDefaultLimit
	if a.Limit != nil {
		limit = *a.Limit
	}
	return query, limit, nil
}

type agentMemorySearcher struct {
	search toolSearch
}

func newAgentMemorySearch(search toolSearch) (toolcontract.Tool, error) {
	return toolcontract.NewFunc[agentMemorySearchRequest, memoryResults](agentMemorySearchDefinition(), (&agentMemorySearcher{search: search}).run)
}

func agentMemorySearchDefinition() toolcontract.FuncConfig {
	return toolcontract.FuncConfig{
		Name: rpc.ModelCallerPolicy().SearchToolName, Effect: toolcontract.EffectSafe, Description: agentMemorySearchDescription,
	}
}

func (a *agentMemorySearcher) run(ctx context.Context, req agentMemorySearchRequest) (memoryResults, error) {
	query, limit, err := req.normalized()
	if err != nil {
		return memoryResults{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", rpc.ModelCallerPolicy().SearchToolName, err))
	}
	items, err := a.search.Search(ctx, query, limit)
	if err != nil {
		return memoryResults{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", rpc.ModelCallerPolicy().SearchToolName, err))
	}
	return memorySearchResults(items), nil
}

func (agentMemorySearchRequest) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{"limit": {Maximum: new(float64(agentMemorySearchMaxLimit))}}}
}
