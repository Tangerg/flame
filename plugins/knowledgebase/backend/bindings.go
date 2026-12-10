package main

import (
	"context"
	"errors"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

const (
	contribution      = "knowledgebase-operations"
	researchArtifacts = "research-artifacts"
)

func requirementSlot(requirement string) string {
	return backend.RequirementSlot(contribution, requirement)
}

// dependency is the provider installation the caller selected among those
// Runtime planned for the requirement; an unplanned installation is absent.
func (l *library) dependency(requirement, installation string) (frame.Service, bool) {
	for _, imported := range l.imports[requirementSlot(requirement)] {
		if string(imported.Source.InstallationID) == installation {
			return imported.Service, true
		}
	}
	return nil, false
}

func callDependency[Input, Output any](ctx context.Context, service frame.Service, method frame.TypedMethod[Input, Output], input Input) (Output, error) {
	var zero Output
	if method.Method().Kind() != frame.Query {
		return zero, errors.New("knowledge base: a dependency serves only queries")
	}
	return method.Query(ctx, service, input)
}
