package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	ItemsList    Name = "items.list"
	ItemsGet     Name = "items.get"
	ItemsResult  Name = "items.result"
	ItemsResults Name = "items.results"
)

func registerItems(registry *Registry) {
	registry.query(MethodMeta{Name: ItemsGet, GoName: "GetItem", Errors: []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrItemNotCommitted,
	}}, (*Handler).GetItem)
	registry.query(MethodMeta{Name: ItemsList, GoName: "ListItems", Errors: []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrHistoryChanged,
	}, CapabilityRules: descendantsRequireChildRuns("includeChildren")}, (*Handler).ListItems)
	registry.query(MethodMeta{Name: ItemsResult, GoName: "GetItemResult", Errors: []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrResultUnavailable,
	}}, (*Handler).GetItemResult)
	registry.query(MethodMeta{Name: ItemsResults, GoName: "ListItemResults", Errors: []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrSourceChanged,
	}, CapabilityRules: descendantsRequireChildRuns("includeChildren")}, (*Handler).ListItemResults)
}
