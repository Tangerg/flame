package runs

import (
	"fmt"

	"github.com/Tangerg/flame/packages/go-sdk/background"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

type backgroundOpening uint8

const (
	backgroundAnySession backgroundOpening = iota
	backgroundDedicatedSession
	backgroundReviewSession
)

type backgroundPolicy struct {
	server  string
	opening backgroundOpening
	tools   domaintool.Profile
}

func backgroundPolicyFor(kind background.SourceKind) backgroundPolicy {
	const methodServer = "methods"
	switch kind {
	case background.Schedule, background.FileWatch:
		return backgroundPolicy{server: string(kind)}
	case background.GitHubIssue:
		return backgroundPolicy{server: string(kind), opening: backgroundDedicatedSession, tools: domaintool.ProfileVerification}
	case background.MethodChange:
		return backgroundPolicy{server: methodServer, opening: backgroundDedicatedSession, tools: domaintool.ProfileMethodChange}
	case background.MethodReview:
		return backgroundPolicy{server: methodServer, opening: backgroundReviewSession, tools: domaintool.ProfileMethodReview}
	default:
		return backgroundPolicy{}
	}
}

func (c *StartCommand) BindBackground(source project.BackgroundSource, dedicatedWorkspace bool) error {
	policy := backgroundPolicyFor(source.Kind)
	if policy.server == "" || c.Actor == nil || c.Acceptance == nil || c.Actor.Server().String() != policy.server {
		return fmt.Errorf("%w: background events require an authenticated trigger and a command identity", ErrInvalidStart)
	}
	if err := source.Validate(); err != nil {
		return err
	}
	if policy.opening != backgroundAnySession && !dedicatedWorkspace {
		return fmt.Errorf("%w: this background work requires a dedicated session and workspace", ErrInvalidStart)
	}
	switch policy.opening {
	case backgroundDedicatedSession:
		c.Capabilities.ChildRuns = false
	case backgroundReviewSession:
		if !c.Capabilities.ChildRuns {
			return fmt.Errorf("%w: method review requires direct child Runs", ErrInvalidStart)
		}
	}
	c.Actor = new(c.Actor.WithBackground(source))
	return nil
}
