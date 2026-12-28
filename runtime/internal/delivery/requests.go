package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	RequestsList    Name = "requests.list"
	RequestsGet     Name = "requests.get"
	RequestsPreview Name = "requests.preview"
)

func registerRequests(registry *Registry) {
	registry.query(MethodMeta{Name: RequestsList, GoName: "ListRequests", Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrCapabilityUnavailable}}, (*handler).ListRequests)
	registry.query(MethodMeta{Name: RequestsGet, GoName: "GetRequest", Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrCapabilityUnavailable, protocol.ErrRequestClosed}}, (*handler).GetRequest)
	registry.query(MethodMeta{Name: RequestsPreview, GoName: "PreviewApproval", Errors: []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrCapabilityUnavailable,
		protocol.ErrRequestClosed, protocol.ErrEditForbidden,
		protocol.ErrRememberForbidden, protocol.ErrProposalChanged,
	}}, (*handler).PreviewApproval)
}
