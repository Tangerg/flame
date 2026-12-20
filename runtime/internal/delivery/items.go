package delivery

import (
	"context"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	ItemsList    Name = "items.list"
	ItemsGet     Name = "items.get"
	ItemsResult  Name = "items.result"
	ItemsResults Name = "items.results"
)

func registerItems(registry *Registry) {
	registry.query(MethodMeta{Name: ItemsGet, GoName: "GetItem", Errors: []string{
		protocol.ErrSessionNotFound.Error(), protocol.ErrHistoryChanged.Error(), protocol.ErrItemNotFound.Error(), protocol.ErrItemNotCommitted.Error(),
	}}, func(service interface {
		GetItem(context.Context, protocol.GetItemRequest) (*protocol.Item, error)
	}, ctx context.Context, in protocol.GetItemRequest) (*protocol.Item, error) {
		return service.GetItem(ctx, in)
	})
	registry.query(MethodMeta{Name: ItemsList, GoName: "ListItems", Errors: []string{
		protocol.ErrSessionNotFound.Error(), protocol.ErrHistoryChanged.Error(), protocol.ErrRunNotFound.Error(),
	}, CapabilityRules: descendantsRequireChildRuns("includeChildren")}, func(service interface {
		ListItems(context.Context, protocol.ListItemsRequest) (*protocol.Page[protocol.Item], error)
	}, ctx context.Context, in protocol.ListItemsRequest) (*protocol.Page[protocol.Item], error) {
		return service.ListItems(ctx, in)
	})
	registry.query(MethodMeta{Name: ItemsResult, GoName: "GetItemResult", Errors: []string{
		protocol.ErrSessionNotFound.Error(), protocol.ErrHistoryChanged.Error(), protocol.ErrItemNotFound.Error(), protocol.ErrResultUnavailable.Error(),
	}}, func(service interface {
		GetItemResult(context.Context, protocol.GetItemRequest) (*protocol.ResultRecord, error)
	}, ctx context.Context, in protocol.GetItemRequest) (*protocol.ResultRecord, error) {
		return service.GetItemResult(ctx, in)
	})
	registry.query(MethodMeta{Name: ItemsResults, GoName: "ListItemResults", Errors: []string{
		protocol.ErrSessionNotFound.Error(), protocol.ErrHistoryChanged.Error(), protocol.ErrRunNotFound.Error(), protocol.ErrSourceChanged.Error(),
	}, CapabilityRules: descendantsRequireChildRuns("includeChildren")}, func(service interface {
		ListItemResults(context.Context, protocol.ListResultsRequest) (*protocol.Page[protocol.ResultRecord], error)
	}, ctx context.Context, in protocol.ListResultsRequest) (*protocol.Page[protocol.ResultRecord], error) {
		return service.ListItemResults(ctx, in)
	})
}
