package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/packages/go-sdk/instant"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/plugins/web/internal/capture"
	"github.com/Tangerg/flame/plugins/web/internal/wire"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/tools/web"
)

const (
	maxQueryBytes          = 8192
	maxSearchResponseBytes = 128 << 10
)

type fetchPage func(context.Context, *web.FetchRequest) (string, error)
type searchWeb func(context.Context, *web.SearchRequest) ([]*web.SearchResult, error)

type research struct {
	store  *store
	fetch  fetchPage
	search searchWeb
}

func newResearch(store *store, fetch fetchPage, search searchWeb) (*research, error) {
	if store == nil || !store.db.Valid() || fetch == nil || search == nil {
		return nil, errors.New("web: archive, fetch and search boundaries are required")
	}
	return &research{store: store, fetch: fetch, search: search}, nil
}

func (r *research) searchWeb(ctx context.Context, input web.SearchRequest) (wire.SearchResponse, error) {
	if len(input.Query) > maxQueryBytes {
		return wire.SearchResponse{}, &framecall.Refusal{Code: pluginmcp.InvalidInputCode, Message: fmt.Sprintf("web: search query exceeds %d bytes", maxQueryBytes)}
	}
	prepared, err := input.Prepare()
	if err != nil {
		return wire.SearchResponse{}, errors.Join(&framecall.Refusal{Code: pluginmcp.InvalidInputCode, Message: "web: invalid search request"}, err)
	}
	results, err := r.search(ctx, prepared)
	if err != nil {
		return wire.SearchResponse{}, err
	}
	response, err := web.NewSearchResponse(prepared, results)
	if err != nil {
		return wire.SearchResponse{}, err
	}
	encoded, err := json.Marshal(response)
	if err != nil {
		return wire.SearchResponse{}, err
	}
	if len(encoded) > maxSearchResponseBytes {
		return wire.SearchResponse{}, &framecall.Refusal{Code: refusalResponseTooLarge, Message: fmt.Sprintf("web: search result exceeds %d KiB", maxSearchResponseBytes>>10)}
	}
	result := wire.SearchResponse{Query: response.Query, Results: make([]wire.SearchResult, len(response.Results))}
	for index, source := range response.Results {
		result.Results[index] = wire.SearchResult{
			Title: source.Title, URL: source.URL, Snippet: source.Snippet,
			FaviconURL: source.FaviconURL, PublishedTime: instant.Timestamp{Time: source.PublishedTime}, Source: source.Source,
		}
	}
	return result, nil
}

func (r *research) fetchPage(ctx context.Context, input web.FetchRequest) (capture.Page, error) {
	prepared, err := input.Prepare()
	if err != nil {
		return capture.Page{}, errors.Join(&framecall.Refusal{Code: pluginmcp.InvalidInputCode, Message: "web: invalid fetch request"}, err)
	}
	if err := capture.ValidateURL(prepared.URL); err != nil {
		return capture.Page{}, err
	}
	content, err := r.fetch(ctx, prepared)
	if err != nil {
		return capture.Page{}, err
	}
	response, err := web.NewFetchResponse(prepared, content)
	if err != nil {
		return capture.Page{}, err
	}
	document, err := capture.NewDocument(capture.Content{URL: prepared.URL, Format: response.Format, Text: response.Content})
	if err != nil {
		return capture.Page{}, err
	}
	if err := r.store.capture(ctx, document); err != nil {
		return capture.Page{}, err
	}
	return document.Page(0, capture.MaxPageRunes)
}

func (r *research) browse(ctx context.Context, input wire.BrowseInput) (capture.Page, error) {
	document, err := r.store.read(ctx, input.SnapshotID)
	if err != nil {
		return capture.Page{}, err
	}
	return document.Page(input.Offset, input.Limit)
}
