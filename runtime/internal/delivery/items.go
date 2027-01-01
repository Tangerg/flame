package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	ItemsList          Name = "items.list"
	ItemsGet           Name = "items.get"
	ItemsResult        Name = "items.result"
	ItemsResults       Name = "items.results"
	ItemsResultOrigins Name = "items.resultOrigins"
)

func registerItems(registry *Registry) {
	registry.query(MethodMeta{Name: ItemsGet, GoName: "GetItem", Errors: []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrItemNotCommitted,
	}}, (*handler).GetItem)
	registry.query(MethodMeta{Name: ItemsList, GoName: "ListItems", Errors: []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrHistoryChanged,
	}, CapabilityRules: descendantsRequireChildRuns("includeChildren")}, (*handler).ListItems)
	registry.query(MethodMeta{Name: ItemsResult, GoName: "GetItemResult", Errors: []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrResultUnavailable,
	}}, (*handler).GetItemResult)
	registry.query(MethodMeta{Name: ItemsResultOrigins, GoName: "GetResultOrigins",
		CapabilityRules: descendantsRequireChildRuns("includeChildren")}, (*handler).GetResultOrigins)
	registry.query(MethodMeta{Name: ItemsResults, GoName: "ListItemResults", Errors: []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrSourceChanged,
	}, CapabilityRules: descendantsRequireChildRuns("includeChildren")}, (*handler).ListItemResults)
}
