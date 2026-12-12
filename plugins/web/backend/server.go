package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/plugins/web/internal/capture"
	rpc "github.com/Tangerg/flame/plugins/web/internal/contract"
	"github.com/Tangerg/flame/plugins/web/internal/wire"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/httpreq"
	"github.com/Tangerg/scope/tools/web"
)

func readTool[P, R any](config pluginsdk.ToolConfig, read func(context.Context, P) (R, error)) (tool.Tool, error) {
	config.Effect = tool.EffectSafe
	return pluginsdk.NewTool(config, func(ctx context.Context, input P) (R, error) {
		result, err := read(ctx, input)
		if err == nil {
			return result, nil
		}
		if ctx.Err() != nil {
			return result, errors.Join(err, frame.ContextError(ctx))
		}
		kind, message := tool.FailureKindFailed, "web: read failed"
		if refusal, known := errors.AsType[*frame.Refusal](err); known {
			kind, message = tool.FailureKindRejected, refusal.Message
		} else if _, refused := classify(err); refused {
			kind, message = tool.FailureKindRejected, err.Error()
		}
		failure, failureErr := tool.NewFailure(tool.FailureConfig{Kind: kind, Output: tool.NewTextOutput(message), Cause: err})
		return result, errors.Join(failure, failureErr)
	})
}

const (
	searchTool   = "search"
	fetchTool    = "fetch"
	readPageTool = "read_page"
	requestTool  = "request"
	contribution = "web-operations"
)

const toolSummary = "Search the public web, read pages and query allowed HTTP APIs."

const (
	searchDescription = "Search the web for sources and return page titles, URLs and snippets.\n\n" +
		"Use a focused query for current information or independent sources. Open relevant results with web_fetch to check the evidence before citing them."

	fetchDescription = "Open a public web page by URL and read it as Markdown, HTML or plain text.\n\n" +
		"Open a URL directly when you already have one. Use web_search to find sources or web_request for API responses.\n\n" +
		"The first page contains up to 8,192 characters. Pass snapshot_id and next_offset to web_read_page to continue from the same copy."

	readPageDescription = "Read the next part of a saved web page without fetching it again.\n\n" +
		"Pass snapshot_id from web_fetch and next_offset from the previous result, and continue while next_offset is present. The saved copy does not change between calls. Copies expire; if one is gone, fetch the page again."

	requestDescription = "Send an HTTP GET or HEAD request to an allowed host and return the status, headers and body.\n\n" +
		"Use it for web APIs and raw responses; read pages as text with web_fetch.\n\n" +
		"Only hosts the user allowed in the web plugin settings are reachable. Other hosts, private or local addresses and other methods are refused; ask the user to allow a host instead of retrying.\n\n" +
		"A UTF-8 body is returned as text and any other body as base64, as encoding says. Long bodies are cut off and marked truncated."
)

// The model sees only what this plugin admits: Scope's request and search
// inputs also describe methods, bodies and a recency the plugin refuses.
type searchArgs struct {
	Query          string   `json:"query" jsonschema:"minLength=1" jsonschema_description:"Focused search terms. Include names, dates or exact phrases that distinguish the topic."`
	MaxResults     int      `json:"max_results,omitzero" jsonschema:"minimum=1,maximum=20" jsonschema_description:"Maximum number of search results, from 1 to 20. Defaults to 5."`
	AllowedDomains []string `json:"allowed_domains,omitempty" jsonschema_description:"Restrict results to bare domains such as go.dev. Omit for all domains or when using blocked_domains."`
	BlockedDomains []string `json:"blocked_domains,omitempty" jsonschema_description:"Exclude these bare domains. Omit when using allowed_domains."`
	Recency        string   `json:"recency,omitempty" jsonschema:"enum=day,enum=week,enum=month,enum=year" jsonschema_description:"Restrict results to the past day, week, month or year. Omit for any date."`
}

func (a searchArgs) request() web.SearchRequest {
	return web.SearchRequest{
		Query: a.Query, MaxResults: a.MaxResults, AllowedDomains: a.AllowedDomains, BlockedDomains: a.BlockedDomains, Recency: web.Recency(a.Recency),
	}
}

type requestArgs struct {
	URL       string            `json:"url" jsonschema:"minLength=1" jsonschema_description:"Absolute http(s) URL on a host the user allowed."`
	Method    string            `json:"method,omitempty" jsonschema:"enum=GET,enum=HEAD" jsonschema_description:"Use GET for content or HEAD for headers only. Defaults to GET."`
	Headers   map[string]string `json:"headers,omitempty" jsonschema_description:"Request headers, such as Accept. Host cannot be set."`
	Query     map[string]string `json:"query,omitempty" jsonschema_description:"Query parameters to add to the URL. A name already in the URL's query is refused."`
	TimeoutMS int               `json:"timeout_ms,omitzero" jsonschema:"minimum=1,maximum=120000" jsonschema_description:"Time limit in milliseconds, up to 120000. Defaults to 30000."`
}

func newUnit(research *research, requests *requests) (backend.Unit, error) {
	if research == nil || requests == nil {
		return backend.Unit{}, errors.New("web: research and request owners are required")
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	tools, err := webTools(contracts, research, requests)
	if err != nil {
		return backend.Unit{}, err
	}
	methods, err := implementMethods(contracts, research, requests)
	if err != nil {
		return backend.Unit{}, err
	}
	request := contracts.Request.Method().Name()
	return backend.Unit{
		Name:          "web",
		Contributions: map[string]*plugincontract.Capability{contribution: contracts.Capability},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: methods},
				ToolSummary:   toolSummary,
				Tools:         tools,
				ToolReceipts: func(ctx context.Context, input pluginsdk.ReceiptRequest) (pluginsdk.ToolReceipt, error) {
					if input.Method != requestTool {
						return pluginsdk.ToolReceipt{}, nil
					}
					input.Method = request
					return requests.receipt(ctx, input)
				},
				Receipts: pluginstorage.Receipts(requests.db),
			}, nil
		},
	}, nil
}

func webTools(contracts rpc.Contracts, research *research, requests *requests) ([]tool.Tool, error) {
	search, err := readTool(pluginsdk.ToolConfig{Name: searchTool, Title: "Search the web", Description: searchDescription}, func(ctx context.Context, args searchArgs) (wire.SearchResponse, error) {
		return research.searchWeb(ctx, args.request())
	})
	if err != nil {
		return nil, err
	}
	fetch, err := readTool(pluginsdk.ToolConfig{Name: fetchTool, Title: "Read a web page", Description: fetchDescription}, research.fetchPage)
	if err != nil {
		return nil, err
	}
	readPage, err := readTool(pluginsdk.ToolConfig{Name: readPageTool, Title: "Continue reading a web page", Description: readPageDescription}, research.browse)
	if err != nil {
		return nil, err
	}
	request, err := pluginsdk.NewTool(pluginsdk.ToolConfig{Name: requestTool, Title: "Send an HTTP request", Description: requestDescription}, func(ctx context.Context, _ requestArgs) (httpreq.Response, error) {
		id, err := pluginsdk.ToolCommandID(ctx)
		if err != nil {
			return httpreq.Response{}, err
		}
		input, err := pluginsdk.ToolInput(ctx)
		if err != nil {
			return httpreq.Response{}, err
		}
		response, err := requests.execute(ctx, contracts.Request.Method().Name(), id, input)
		return response, pluginsdk.RefusedToolFailure(err)
	})
	if err != nil {
		return nil, err
	}
	return []tool.Tool{search, fetch, readPage, request}, nil
}

func implementMethods(contracts rpc.Contracts, research *research, requests *requests) ([]frame.Implementation, error) {
	request, requestErr := contracts.Request.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ httpreq.Request) (httpreq.Response, error) {
		return requests.execute(ctx, invocation.Member(), invocation.CommandID(), invocation.Input())
	})
	search, searchErr := contracts.Search.ImplementQuery(func(ctx context.Context, input web.SearchRequest) (wire.SearchResponse, error) {
		response, err := research.searchWeb(ctx, input)
		return response, pluginsdk.Refuse(err, classify)
	})
	fetch, fetchErr := contracts.Fetch.ImplementQuery(func(ctx context.Context, input web.FetchRequest) (capture.Page, error) {
		page, err := research.fetchPage(ctx, input)
		return page, pluginsdk.Refuse(err, classify)
	})
	browse, browseErr := contracts.Browse.ImplementQuery(func(ctx context.Context, input wire.BrowseInput) (capture.Page, error) {
		page, err := research.browse(ctx, input)
		return page, pluginsdk.Refuse(err, classify)
	})
	if err := errors.Join(requestErr, searchErr, fetchErr, browseErr); err != nil {
		return nil, err
	}
	return []frame.Implementation{request, search, fetch, browse}, nil
}
