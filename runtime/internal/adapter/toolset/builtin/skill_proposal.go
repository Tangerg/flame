package builtin

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/samber/lo"
)

const proposalDescription = "Propose saving a reusable workflow as a skill for the user to review.\n\n" +
	"Use it only when the user explicitly asks to save or create a reusable workflow, not just because one seems useful. Do not use it for one-off facts, task progress, temporary fixes or secrets. " +
	"The proposal waits for the user's review; it does not activate or run the skill."

type proposalArgs struct {
	Name         string       `json:"name" jsonschema:"required,minLength=1,maxLength=64,pattern=^[a-z0-9]+(-[a-z0-9]+)*$" jsonschema_description:"Lowercase hyphenated name for the workflow, such as review-go-api. Name the workflow, not the current task."`
	Description  string       `json:"description" jsonschema:"required,minLength=1,maxLength=1024" jsonschema_description:"One or two sentences on what the skill does and when to use it."`
	Instructions string       `json:"instructions" jsonschema:"required,minLength=1,maxLength=1048576" jsonschema_description:"Complete, self-contained instructions for an agent to follow in future work. Leave out this task's progress, temporary context and secrets."`
	Scope        skills.Scope `json:"scope" jsonschema:"required,enum=repository,enum=user" jsonschema_description:"Use repository for this repository only, or user for all of the user's workspaces."`
}

type proposalStatus string

const proposalStatusPendingReview proposalStatus = "pending_review"

type proposalResult struct {
	Status   proposalStatus `json:"status"`
	Name     string         `json:"name"`
	Revision string         `json:"revision"`
	Scope    skills.Scope   `json:"scope"`
}

type SkillProposalSubmitter interface {
	SubmitProposal(ctx context.Context, cwd string, proposal skills.Proposal) (skills.ProposalRef, error)
}

type proposer struct {
	proposals SkillProposalSubmitter
}

func NewProposal(proposals SkillProposalSubmitter) (toolcontract.Tool, error) {
	if lo.IsNil(proposals) {
		return nil, fmt.Errorf("%s: Skill proposal submitter is required", builtincontract.ProposeSkill)
	}
	return toolcontract.NewFunc[proposalArgs, proposalResult](
		toolcontract.FuncConfig{Name: string(builtincontract.ProposeSkill), Description: proposalDescription},
		(&proposer{proposals: proposals}).run,
	)
}

func (p *proposer) run(ctx context.Context, input proposalArgs) (proposalResult, error) {
	sessionID := executionctx.SessionID(ctx)
	if sessionID.IsZero() {
		return proposalResult{}, fmt.Errorf("%s: no active session", builtincontract.ProposeSkill)
	}
	if err := sessionID.Validate(); err != nil {
		return proposalResult{}, fmt.Errorf("%s: active %w", builtincontract.ProposeSkill, err)
	}
	cwd, attached := executionctx.WorkspaceCWD(ctx)
	if !attached {
		return proposalResult{}, fmt.Errorf("%s: no attached Run workspace", builtincontract.ProposeSkill)
	}
	if err := input.Scope.Validate(); err != nil {
		return proposalResult{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: scope must be repository or user: %w", builtincontract.ProposeSkill, err))
	}
	proposal := skills.Proposal{
		Scope:         input.Scope,
		Name:          strings.TrimSpace(input.Name),
		Description:   strings.TrimSpace(input.Description),
		Instructions:  strings.TrimSpace(input.Instructions),
		Origin:        skills.ProposalOriginRequested,
		SourceSession: sessionID.String(),
	}
	if validateErr := proposal.Validate(); validateErr != nil {
		return proposalResult{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: invalid proposal: %w", builtincontract.ProposeSkill, validateErr))
	}
	ref, err := p.proposals.SubmitProposal(ctx, cwd, proposal)
	if err != nil {
		err = fmt.Errorf("%s: submit proposal: %w", builtincontract.ProposeSkill, err)
		if !errors.Is(err, plugin.ErrCommandUnconfirmed) {
			err = pluginsdk.DefiniteToolFailure(err)
		}
		return proposalResult{}, err
	}
	return proposalResult{
		Status:   proposalStatusPendingReview,
		Name:     ref.Name,
		Revision: ref.Revision,
		Scope:    ref.Scope,
	}, nil
}
