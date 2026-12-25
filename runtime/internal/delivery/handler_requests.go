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

func requestError(err error) error {
	switch {
	case errors.Is(err, sessions.ErrHistoryChanged):
		return protocol.ErrHistoryChanged
	case errors.Is(err, runs.ErrRunFinished):
		return protocol.ErrRunFinished
	case errors.Is(err, runs.ErrRunNotFound):
		return protocol.ErrNotFound
	case errors.Is(err, transcript.ErrNotRoot):
		return protocol.ErrInvalidParams
	}
	return wireSessionErr(wirePageError(err))
}

func (s *Handler) ListRequests(ctx context.Context, in protocol.ListRequestsRequest) (*protocol.Page[protocol.Request], error) {
	id, err := optionalSessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	if id.IsZero() && in.HistoryID != "" {
		return nil, protocol.ErrInvalidParams
	}
	rootID, err := wireIdentity("rootRunId", in.RootRunID, identity.ParseOptionalRun)
	if err != nil {
		return nil, err
	}
	limit, position, err := s.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	page, err := s.queries.Requests(ctx, sessions.RequestFilter{SessionID: id, HistoryID: in.HistoryID, RootRunID: rootID, Kind: string(in.Kind)}, position, limit)
	if err != nil {
		return nil, requestError(err)
	}
	return s.presentRequestPage(ctx, page)
}

func (s *Handler) presentRequestPage(ctx context.Context, page pagination.Page[sessions.RequestRow]) (*protocol.Page[protocol.Request], error) {
	items := make([]protocol.Request, 0, len(page.Rows))
	actions := make(map[*sessions.RequestSet]protocol.Action)
	for _, row := range page.Rows {
		action, ok := actions[row.Set]
		if !ok {
			action = s.answerAction(ctx, row.Set.Root)
			actions[row.Set] = action
		}
		request, err := presentRequest(s.approvals, row, action)
		if err != nil {
			return nil, err
		}
		items = append(items, request)
	}
	return protocol.NewPageWithCursor(items, s.pageCursor(ctx, page.NextCursor)), nil
}

func (s *Handler) answerAction(ctx context.Context, root sessions.RunRecord) protocol.Action {
	return s.presentWork(ctx, root, s.runStreams.ControlState(root.Run)).Actions.Respond
}

func (s *Handler) readRequest(ctx context.Context, key protocol.SessionKey, id string) (sessions.RequestRow, error) {
	sessionID, err := sessionParameter(key.SessionID)
	if err != nil {
		return sessions.RequestRow{}, err
	}
	item, err := requestItemID(id)
	if err != nil {
		return sessions.RequestRow{}, err
	}
	page, err := s.queries.Requests(ctx, sessions.RequestFilter{SessionID: sessionID, HistoryID: key.HistoryID, ItemID: item}, "", 1)
	if err != nil {
		return sessions.RequestRow{}, requestError(err)
	}
	if len(page.Rows) == 0 {
		return sessions.RequestRow{}, protocol.ErrRequestClosed
	}
	return page.Rows[0], nil
}

func (s *Handler) GetRequest(ctx context.Context, in protocol.GetRequestRequest) (*protocol.Request, error) {
	row, err := s.readRequest(ctx, in.SessionKey, in.RequestID)
	if err != nil {
		return nil, err
	}
	out, err := presentRequest(s.approvals, row, s.answerAction(ctx, row.Set.Root))
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Handler) readOpenSet(ctx context.Context, key protocol.SessionKey, root string) (sessions.RequestSet, error) {
	sessionID, err := sessionParameter(key.SessionID)
	if err != nil {
		return sessions.RequestSet{}, err
	}
	id, err := runParameter(root)
	if err != nil {
		return sessions.RequestSet{}, err
	}
	set, err := s.queries.OpenRequests(ctx, sessionID, key.HistoryID, id)
	if err != nil {
		return sessions.RequestSet{}, requestError(err)
	}
	return set, nil
}

func (s *Handler) OpenRequestSet(ctx context.Context, in protocol.OpenSetRequest) (*protocol.AnswerSet, error) {
	set, err := s.readOpenSet(ctx, in.SessionKey, in.RootRunID)
	if err != nil {
		return nil, err
	}
	return presentOpenSet(s.approvals, set, s.answerAction(ctx, set.Root))
}

func presentOpenSet(policy *approvals.RuntimePolicy, set sessions.RequestSet, action protocol.Action) (*protocol.AnswerSet, error) {
	key := protocol.SessionKey{SessionID: set.Root.SessionID().String(), HistoryID: set.Root.HistoryID}
	out := &protocol.AnswerSet{SessionKey: key, RootRunID: set.Root.ID().String(), Condition: action.Condition, RequiredCount: set.Root.RequiredCount, Requests: make([]protocol.Request, 0, len(set.Requests))}
	for _, entry := range set.Requests {
		request, err := presentRequest(policy, sessions.RequestRow{Set: &set, Request: entry}, action)
		if err != nil {
			return nil, err
		}
		out.Requests = append(out.Requests, request)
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
		arguments := a.Arguments
		proposed := proposal(row, arguments)
		choices, err := rememberChoices(policy, row, arguments, proposed.Digest)
		if err != nil {
			return protocol.Request{}, err
		}
		out.Kind = protocol.RequestApproval
		out.Options = protocol.RequestOptions{Proposal: &proposed, EditablePaths: a.EditablePaths(arguments), Remember: choices}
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
	out.Options = protocol.RequestOptions{Fields: asked.Fields}
	return out, nil
}

func proposal(row sessions.RequestRow, args tool.Arguments) protocol.Proposal {
	a := row.Request.Approval
	ref := presentToolID(a.Tool, a.SourceFingerprint)
	target := protocol.Ref{Type: "Workspace", ID: row.Set.WorkspaceID}
	if ref.ServerID != "" {
		target = protocol.Ref{Type: "MCPServer", ID: ref.ServerID}
	}
	if target.ID == "" {
		target = protocol.Ref{Type: "Session", ID: row.Set.Root.SessionID().String()}
	}
	label := toolTarget(a.Tool, a.Tool.PublishedName(a.QualifiedName), args)
	cause := a.Risk(args)
	level := protocol.RiskLevel(cause.Risk())
	if cause == approval.PromptCatastrophicCommand {
		level = protocol.RiskCritical
	}
	risk := protocol.Risk{Level: level, Reasons: []string{string(cause)}, Reversible: a.Tool.SafetyClass() == tool.SafetyClassSafe}
	digest := identity.DigestStrings("proposal", row.Request.Item.ID().String(), ref.Fingerprint, row.Set.WorkspaceID, target.Type, target.ID, label, a.InputSchema, args.Canonical(), string(a.Tool.SafetyClass()), string(cause))
	return protocol.Proposal{Tool: ref, Title: a.Title, Target: target, TargetLabel: label, Arguments: jsontext.Value(args.Canonical()), Schema: jsontext.Value(a.InputSchema), Digest: digest.String(), Risk: risk, Effects: []string{string(a.Tool.SafetyClass())}}
}

func rememberChoices(policy *approvals.RuntimePolicy, row sessions.RequestRow, args tool.Arguments, digest string) ([]protocol.RememberChoice, error) {
	a := row.Request.Approval
	value, err := a.Tool.ApprovalSubject(args)
	if err != nil {
		return []protocol.RememberChoice{}, nil
	}
	subject := policy.InvocationSubject(a.Tool, row.Set.WorkspaceID, value)
	var choices []protocol.RememberChoice
	for _, scope := range []approval.Scope{approval.ScopeSession, approval.ScopeWorkspace, approval.ScopeGlobal} {
		if scope == approval.ScopeWorkspace && row.Set.WorkspaceID == "" {
			continue
		}
		target, err := a.Remember(row.Set.Root.SessionID(), row.Set.WorkspaceID, args, scope, approval.Allow).Target()
		if err != nil {
			return nil, err
		}
		choices = append(choices, protocol.RememberChoice{
			ID:        identity.DigestStrings("remember", digest, string(scope), target.Key()).String(),
			RuleScope: protocol.RuleScope{Scope: approvalScopes.mustWire(target.Kind()), ScopeID: target.Key()},
			Subject:   presentMatchSubject(a.Tool, subject), Label: string(scope), RequiresExplicitConsent: scope != approval.ScopeSession,
		})
	}
	return choices, nil
}
