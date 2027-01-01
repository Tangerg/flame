package delivery

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
)

func requestID(item identity.ItemID) string { return "req_" + item.String() }

func requestItemID(id string) (identity.ItemID, error) {
	value, ok := strings.CutPrefix(id, "req_")
	if !ok {
		return identity.ItemID{}, protocol.ErrRequestClosed
	}
	item, err := identity.ParseItem(value)
	if err != nil {
		return identity.ItemID{}, protocol.ErrRequestClosed
	}
	return item, nil
}

func wireRequestError(err error) error {
	switch {
	case errors.Is(err, sessions.ErrHistoryChanged):
		return protocol.ErrHistoryChanged
	case errors.Is(err, runs.ErrFinished):
		return protocol.ErrRunFinished
	case errors.Is(err, runs.ErrNotFound):
		return protocol.ErrNotFound
	case errors.Is(err, transcript.ErrNotRoot):
		return protocol.ErrInvalidParams
	}
	return wireSessionError(wirePageError(err))
}

func (h *handler) ListRequests(ctx context.Context, in protocol.ListRequestsRequest) (*protocol.Page[protocol.Request], error) {
	id, err := optionalSessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	rootID, err := wireIdentity("rootRunId", in.RootRunID, identity.ParseOptionalRun)
	if err != nil {
		return nil, err
	}
	limit, position, err := h.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	page, err := h.Queries.Requests(ctx, sessions.RequestFilter{SessionID: id, HistoryID: in.HistoryID, RootRunID: rootID, Kind: string(in.Kind)}, position, limit)
	if err != nil {
		return nil, wireRequestError(err)
	}
	return h.presentRequestPage(ctx, page)
}

func (h *handler) presentRequestPage(ctx context.Context, page pagination.Page[sessions.RequestRow]) (*protocol.Page[protocol.Request], error) {
	items := make([]protocol.Request, 0, len(page.Rows))
	actions := make(map[*sessions.RequestSet]protocol.Action)
	for _, row := range page.Rows {
		action, ok := actions[row.Set]
		if !ok {
			action = h.answerAction(ctx, row.Set.Root)
			actions[row.Set] = action
		}
		request, err := presentRequest(h.Approvals, row, action)
		if err != nil {
			return nil, err
		}
		items = append(items, request)
	}
	return protocol.NewPageWithCursor(items, h.pageCursor(ctx, page.NextCursor)), nil
}

func (h *handler) answerAction(ctx context.Context, root sessions.RunState) protocol.Action {
	return h.runActions(ctx, root, h.RunStreams.ControlState(root.Run)).Respond
}

func (h *handler) readRequest(ctx context.Context, key protocol.SessionKey, id string) (sessions.RequestRow, error) {
	sessionID, err := sessionParameter(key.SessionID)
	if err != nil {
		return sessions.RequestRow{}, err
	}
	item, err := requestItemID(id)
	if err != nil {
		return sessions.RequestRow{}, err
	}
	page, err := h.Queries.Requests(ctx, sessions.RequestFilter{SessionID: sessionID, HistoryID: key.HistoryID, ItemID: item}, "", 1)
	if err != nil {
		return sessions.RequestRow{}, wireRequestError(err)
	}
	if len(page.Rows) == 0 {
		return sessions.RequestRow{}, protocol.ErrRequestClosed
	}
	return page.Rows[0], nil
}

func (h *handler) GetRequest(ctx context.Context, in protocol.GetRequestRequest) (*protocol.Request, error) {
	row, err := h.readRequest(ctx, in.SessionKey, in.RequestID)
	if err != nil {
		return nil, err
	}
	out, err := presentRequest(h.Approvals, row, h.answerAction(ctx, row.Set.Root))
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (h *handler) readOpenSet(ctx context.Context, key protocol.SessionKey, root string) (sessions.RequestSet, error) {
	sessionID, err := sessionParameter(key.SessionID)
	if err != nil {
		return sessions.RequestSet{}, err
	}
	id, err := runParameter(root)
	if err != nil {
		return sessions.RequestSet{}, err
	}
	set, err := h.Queries.OpenRequests(ctx, sessionID, key.HistoryID, id)
	if err != nil {
		return sessions.RequestSet{}, wireRequestError(err)
	}
	return set, nil
}

func presentRequests(policy *approvals.RuntimePolicy, set sessions.RequestSet, action protocol.Action) ([]protocol.Request, error) {
	out := make([]protocol.Request, len(set.Requests))
	for i, entry := range set.Requests {
		request, err := presentRequest(policy, sessions.RequestRow{Set: &set, Request: entry}, action)
		if err != nil {
			return nil, err
		}
		out[i] = request
	}
	return out, nil
}

func presentRequest(policy *approvals.RuntimePolicy, row sessions.RequestRow, action protocol.Action) (protocol.Request, error) {
	root, item := row.Set.Root, row.Request.Item
	out := protocol.Request{
		SessionKey: protocol.SessionKey{SessionID: item.SessionID().String(), HistoryID: root.HistoryID},
		ID:         requestID(item.ID()), RootRunID: root.ID().String(), RunID: item.RunID().String(), ItemID: item.ID().String(),
		CreatedAt: item.OccurredAt(), RequiredCount: root.RequiredCount, Answer: action,
	}
	if action.Reason == protocol.ErrCapabilityUnavailable.Code() {
		out.Kind = protocol.RequestUnavailable
		return out, nil
	}
	if a := row.Request.Approval; a != nil {
		target, err := a.Tool.Ref.ApprovalTarget(a.Arguments)
		if err != nil {
			return protocol.Request{}, err
		}
		proposed := proposal(row, target)
		choices, err := rememberChoices(policy, row, target, proposed.Digest)
		if err != nil {
			return protocol.Request{}, err
		}
		out.Kind = protocol.RequestApproval
		out.Options = protocol.RequestOptions{Proposal: &proposed, EditableFields: a.EditableFields(), Remember: choices}
		return out, nil
	}
	asked, ok := item.Question()
	if !ok {
		return protocol.Request{}, fmt.Errorf("delivery: request item %q asks nothing", item.ID())
	}
	if review := asked.Review; review != nil {
		out.Kind = protocol.RequestPlanReview
		out.Options = protocol.RequestOptions{Plan: presentPlan(out.SessionID, review.Proposal)}
		return out, nil
	}
	out.Kind = protocol.RequestQuestion
	out.Options = protocol.RequestOptions{Asker: asked.Asker.Clone(), Fields: question.CloneAll(asked.Fields)}
	return out, nil
}

func proposal(row sessions.RequestRow, target tool.ApprovalTarget) protocol.Proposal {
	args := target.Arguments()
	a := row.Request.Approval
	id := presentToolID(a.Tool)
	label := toolTarget(a.Tool.Ref, a.Name, target)
	cause := a.Risk(target)
	level := protocol.RiskLevel(cause.Risk())
	if cause == approval.PromptCatastrophicCommand {
		level = protocol.RiskCritical
	}
	digest := identity.DigestStrings("proposal", row.Request.Item.ID().String(), a.Tool.Ref.String(), id.Fingerprint, row.Set.WorkspaceID, label, a.InputSchema, args.Canonical(), string(cause))
	return protocol.Proposal{
		Tool: id, Title: a.Title, TargetLabel: label, Arguments: jsontext.Value(args.Canonical()), Digest: digest.String(),
		Risk: protocol.Risk{Level: level, Reasons: []string{string(cause)}},
	}
}

func rememberChoices(policy *approvals.RuntimePolicy, row sessions.RequestRow, reviewed tool.ApprovalTarget, digest string) ([]protocol.RememberChoice, error) {
	a := row.Request.Approval
	subject := policy.InvocationSubject(a.Tool.Ref, row.Set.WorkspaceID, reviewed.Subject())
	var choices []protocol.RememberChoice
	for _, scope := range []approval.Scope{approval.ScopeSession, approval.ScopeWorkspace, approval.ScopeGlobal} {
		if scope == approval.ScopeWorkspace && row.Set.WorkspaceID == "" {
			continue
		}
		target, err := a.Remember(row.Set.Root.SessionID(), row.Set.WorkspaceID, reviewed, scope, approval.Allow).Target()
		if err != nil {
			return nil, err
		}
		choices = append(choices, protocol.RememberChoice{
			ID:        identity.DigestStrings("remember", digest, string(scope), target.Key()).String(),
			RuleScope: protocol.RuleScope{Scope: approvalScopes.mustWire(target.Kind()), ScopeID: target.Key()},
			Subject:   presentMatchSubject(a.Tool.Ref, subject), Label: string(scope), RequiresExplicitConsent: scope != approval.ScopeSession,
		})
	}
	return choices, nil
}
