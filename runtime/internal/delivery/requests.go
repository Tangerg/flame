package delivery

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	RequestsList    Name = "requests.list"
	RequestsGet     Name = "requests.get"
	RequestsOpenSet Name = "requests.openSet"
	RequestsPreview Name = "requests.preview"
)

func registerRequests(registry *Registry) {
	registry.query(MethodMeta{Name: RequestsList, GoName: "ListRequests", Errors: []string{protocol.ErrSessionNotFound.Error(), protocol.ErrHistoryChanged.Error(), protocol.ErrCapabilityNotNeg.Error(), protocol.ErrRunNotRoot.Error()}}, func(service interface {
		ListRequests(context.Context, protocol.ListRequestsRequest) (*protocol.Page[protocol.Request], error)
	}, ctx context.Context, in protocol.ListRequestsRequest) (*protocol.Page[protocol.Request], error) {
		return service.ListRequests(ctx, in)
	})
	registry.query(MethodMeta{Name: RequestsGet, GoName: "GetRequest", Errors: []string{protocol.ErrSessionNotFound.Error(), protocol.ErrHistoryChanged.Error(), protocol.ErrCapabilityNotNeg.Error(), protocol.ErrRequestClosed.Error()}}, func(service interface {
		GetRequest(context.Context, protocol.GetRequestRequest) (*protocol.Request, error)
	}, ctx context.Context, in protocol.GetRequestRequest) (*protocol.Request, error) {
		return service.GetRequest(ctx, in)
	})
	registry.query(MethodMeta{Name: RequestsOpenSet, GoName: "OpenRequestSet", Errors: []string{protocol.ErrSessionNotFound.Error(), protocol.ErrHistoryChanged.Error(), protocol.ErrCapabilityNotNeg.Error(), protocol.ErrRunFinished.Error(), protocol.ErrRunNotFound.Error(), protocol.ErrRunNotRoot.Error()}}, func(service interface {
		OpenRequestSet(context.Context, protocol.OpenSetRequest) (*protocol.AnswerSet, error)
	}, ctx context.Context, in protocol.OpenSetRequest) (*protocol.AnswerSet, error) {
		return service.OpenRequestSet(ctx, in)
	})
	registry.query(MethodMeta{Name: RequestsPreview, GoName: "PreviewApproval", Errors: []string{protocol.ErrSessionNotFound.Error(), protocol.ErrHistoryChanged.Error(), protocol.ErrCapabilityNotNeg.Error(), protocol.ErrRequestClosed.Error(), protocol.ErrEditForbidden.Error(), protocol.ErrRememberForbidden.Error(), protocol.ErrProposalChanged.Error(), protocol.ErrConditionStale.Error(), protocol.ErrAnswerInvalid.Error(), protocol.ErrRunStopping.Error(), protocol.ErrRuleConflict.Error()}}, func(service interface {
		PreviewApproval(context.Context, protocol.PreviewRequest) (*protocol.ApprovalPreview, error)
	}, ctx context.Context, in protocol.PreviewRequest) (*protocol.ApprovalPreview, error) {
		return service.PreviewApproval(ctx, in)
	})
}
