package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/plugins/web/internal/capture"
	rpc "github.com/Tangerg/flame/plugins/web/internal/contract"
	"github.com/Tangerg/flame/plugins/web/internal/wire"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	sdk "github.com/Tangerg/go-sdk/mcp"

	"github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/httpreq"
	"github.com/Tangerg/scope/tools/web"
)

func readTool[P, R any](name, description string, read func(context.Context, P) (R, error)) (tool.Tool, error) {
	return pluginsdk.NewTool(tool.FuncConfig{Name: name, Description: description, Effect: tool.EffectSafe}, func(ctx context.Context, input P) (R, error) {
		result, err := read(ctx, input)
		if err == nil {
			return result, nil
		}
		if ctx.Err() != nil {
			return result, errors.Join(err, frame.ContextError(ctx))
		}
		kind, message := tool.FailureKindFailed, "web: read failed"
		if refusal, known := errors.AsType[*framecall.Refusal](err); known {
			kind, message = tool.FailureKindRejected, refusal.Message
		} else if _, refused := classify(err); refused {
			kind, message = tool.FailureKindRejected, err.Error()
		}
		failure, failureErr := tool.NewFailure(tool.FailureConfig{Kind: kind, Output: tool.NewTextOutput(message), Cause: err})
		return result, errors.Join(failure, failureErr)
	})
}

const (
	searchTool       = "search"
	fetchTool        = "fetch"
	readPageTool     = "read_page"
	requestTool      = "request"
	capabilityExport = "web"
)

const serverInstructions = "Search the web, read pages, and call HTTP APIs."

const (
	searchDescription = "Search the web for pages, with their titles, URLs and snippets.\n\n" +
		"Use it for current information or to find sources, then read a result with web_fetch."

	fetchDescription = "Fetch a web page by URL as markdown.\n\n" +
		"Use it for a URL the user gave you or a web_search result. The page must be publicly reachable; call HTTP APIs with web_request.\n\n" +
		"The result holds the start of the page, and total_runes is its full length in characters. When next_offset is present, continue with web_read_page instead of fetching again."

	readPageDescription = "Continue reading a page fetched with web_fetch.\n\n" +
		"Pass snapshot_id from web_fetch and next_offset from the previous result, and continue while next_offset is present. The saved copy does not change between calls. Copies expire; if one is gone, fetch the page again."

	requestDescription = "Send an HTTP GET or HEAD request to an allowed host and return the status, headers and body.\n\n" +
		"Use it for web APIs and raw responses; read pages as text with web_fetch.\n\n" +
		"Only hosts the user allowed in the web plugin settings are reachable. Other hosts, private or local addresses and other methods are refused; ask the user to allow a host instead of retrying.\n\n" +
		"A UTF-8 body is returned as text and any other body as base64, as encoding says. Long bodies are cut off and marked truncated."
)

// The model sees only what this plugin admits: Scope's request and search
// inputs also describe methods, bodies and a recency the plugin refuses.
type searchArgs struct {
	Query          string   `json:"query" jsonschema:"minLength=1" jsonschema_description:"What to search for. Include the year when you need recent information."`
	MaxResults     int      `json:"max_results,omitzero" jsonschema:"minimum=1,maximum=20" jsonschema_description:"Most results to return, up to 20. Defaults to 5."`
	AllowedDomains []string `json:"allowed_domains,omitempty" jsonschema_description:"Only return results from these domains, such as go.dev. Cannot be combined with blocked_domains."`
	BlockedDomains []string `json:"blocked_domains,omitempty" jsonschema_description:"Leave out results from these domains. Cannot be combined with allowed_domains."`
	Recency        string   `json:"recency,omitempty" jsonschema:"enum=day,enum=week,enum=month,enum=year" jsonschema_description:"Only return results from the last day, week, month or year."`
}

func (a searchArgs) request() web.SearchRequest {
	return web.SearchRequest{
		Query: a.Query, MaxResults: a.MaxResults, AllowedDomains: a.AllowedDomains, BlockedDomains: a.BlockedDomains, Recency: web.Recency(a.Recency),
	}
}

type requestArgs struct {
	URL       string            `json:"url" jsonschema:"minLength=1" jsonschema_description:"Absolute http(s) URL on a host the user allowed."`
	Method    string            `json:"method,omitempty" jsonschema:"enum=GET,enum=HEAD" jsonschema_description:"GET (default) or HEAD."`
	Headers   map[string]string `json:"headers,omitempty" jsonschema_description:"Request headers, such as Accept. Host cannot be set."`
	Query     map[string]string `json:"query,omitempty" jsonschema_description:"Query parameters to add to the URL. A name already in the URL's query is refused."`
	TimeoutMS int               `json:"timeout_ms,omitzero" jsonschema:"minimum=1,maximum=120000" jsonschema_description:"Time limit in milliseconds, up to 120000. Defaults to 30000."`
}

func newServer(research *research, requests *requests) (*sdk.Server, error) {
	if research == nil || requests == nil {
		return nil, errors.New("web: research and request owners are required")
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		return nil, err
	}
	server := sdk.NewServer(&sdk.Implementation{Name: "flame.web", Version: "2.0.0"}, &sdk.ServerOptions{Instructions: serverInstructions})
	backend, err := pluginmcp.NewBackend(server)
	if err != nil {
		return nil, err
	}
	tools, err := webTools(contracts, research, requests)
	if err != nil {
		return nil, err
	}
	if err := pluginsdk.RegisterTools(server, tools...); err != nil {
		return nil, err
	}
	if err := registerMethods(backend, contracts, research, requests); err != nil {
		return nil, err
	}
	if err := backend.Publish(); err != nil {
		return nil, err
	}
	return server, nil
}

func webTools(contracts rpc.Contracts, research *research, requests *requests) ([]tool.Tool, error) {
	search, err := readTool(searchTool, searchDescription, func(ctx context.Context, args searchArgs) (wire.SearchResponse, error) {
		return research.searchWeb(ctx, args.request())
	})
	if err != nil {
		return nil, err
	}
	fetch, err := readTool(fetchTool, fetchDescription, research.fetchPage)
	if err != nil {
		return nil, err
	}
	readPage, err := readTool(readPageTool, readPageDescription, research.browse)
	if err != nil {
		return nil, err
	}
	request, err := pluginsdk.NewTool(tool.FuncConfig{Name: requestTool, Description: requestDescription}, func(ctx context.Context, _ requestArgs) (wire.HTTPResponse, error) {
		id, err := pluginsdk.ToolCommandID(ctx)
		if err != nil {
			return wire.HTTPResponse{}, err
		}
		input, err := pluginmcp.RequestInput(ctx)
		if err != nil {
			return wire.HTTPResponse{}, err
		}
		response, err := requests.execute(ctx, contracts.Request.Name(), id, input)
		return response, pluginsdk.RefusedToolFailure(err)
	})
	if err != nil {
		return nil, err
	}
	return []tool.Tool{search, fetch, readPage, request}, nil
}

func registerMethods(backend *pluginmcp.Backend, contracts rpc.Contracts, research *research, requests *requests) error {
	toolReceipts, err := pluginsdk.ToolReceiptQuery()
	if err != nil {
		return err
	}
	return errors.Join(
		pluginstorage.RegisterReceipts(backend, requests.db),
		contracts.Request.RegisterServer(backend, nil, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[httpreq.Request]) (wire.HTTPResponse, error) {
			input, err := command.RequestInput()
			if err != nil {
				return wire.HTTPResponse{}, err
			}
			return requests.execute(ctx, contracts.Request.Name(), string(command.ID), input)
		}),
		toolReceipts.RegisterServer(backend, nil, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[pluginmcp.ReceiptRequest]) (pluginsdk.ToolReceipt, error) {
			input := command.Input
			if input.Method != requestTool {
				return pluginsdk.ToolReceipt{}, nil
			}
			input.Method = contracts.Request.Name()
			return requests.receipt(ctx, input)
		}),
		contracts.Search.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[web.SearchRequest]) (wire.SearchResponse, error) {
			return research.searchWeb(ctx, command.Input)
		}),
		contracts.Fetch.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[web.FetchRequest]) (capture.Page, error) {
			return research.fetchPage(ctx, command.Input)
		}),
		contracts.Browse.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.BrowseInput]) (capture.Page, error) {
			return research.browse(ctx, command.Input)
		}),
		backend.BindCapability(capabilityExport, contracts.Capability),
	)
}
