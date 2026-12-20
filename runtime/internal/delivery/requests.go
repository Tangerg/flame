package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	RequestsList    Name = "requests.list"
	RequestsGet     Name = "requests.get"
	RequestsOpenSet Name = "requests.openSet"
	RequestsPreview Name = "requests.preview"
)

func registerRequests(registry *Registry) {
	registry.query(MethodMeta{Name: RequestsList, GoName: "ListRequests", Errors: []error{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrCapabilityUnavailable}}, (*Handler).ListRequests)
	registry.query(MethodMeta{Name: RequestsGet, GoName: "GetRequest", Errors: []error{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrCapabilityUnavailable, protocol.ErrRequestClosed}}, (*Handler).GetRequest)
	registry.query(MethodMeta{Name: RequestsOpenSet, GoName: "OpenRequestSet", Errors: []error{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrCapabilityUnavailable, protocol.ErrRunFinished}}, (*Handler).OpenRequestSet)
	registry.query(MethodMeta{Name: RequestsPreview, GoName: "PreviewApproval", Errors: []error{
		protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrCapabilityUnavailable,
		protocol.ErrRequestClosed, protocol.ErrEditForbidden,
		protocol.ErrRememberForbidden, protocol.ErrProposalChanged,
	}}, (*Handler).PreviewApproval)
}
