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
	return tool.NewFunc(tool.FuncConfig{Name: name, Description: description, Effect: tool.EffectSafe}, func(ctx context.Context, input P) (R, error) {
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
	searchDescription = "Search the web and return matching pages with their titles, URLs and snippets.\n\n" +
		"Use it to find current information, or sources when you do not have a URL yet. Read a result in full with web_fetch.\n\n" +
		"Each call returns up to max_results results (default 5). The `hour` recency is not supported; use `day` instead."

	fetchDescription = "Fetch a web page by URL and return the start of its content as markdown.\n\n" +
		"Use it to read a URL the user gave you or a web_search result in full. The page must be reachable from the public internet. To call an HTTP API, use web_request instead.\n\n" +
		"Each call returns the first part of the page, and totalRunes gives its full length in characters. When nextOffset is present, the page continues: read the rest with web_read_page using the snapshotId and nextOffset rather than fetching the page again."

	readPageDescription = "Read more of a page fetched with web_fetch, starting at a character offset.\n\n" +
		"Pass the snapshotId from web_fetch and the nextOffset from the previous result, and continue while nextOffset is present. This reads the copy saved by web_fetch, so it shows the same version of the page without loading it again.\n\n" +
		"Only recently fetched pages are kept. If a page is no longer available, fetch it again with web_fetch."

	requestDescription = "Send an HTTP GET or HEAD request to an allowed host and return the status, headers and body.\n\n" +
		"Use it to call web APIs and inspect raw responses. To read a web page as text, use web_fetch instead.\n\n" +
		"Only hosts the user has allowed in the web plugin's settings can be reached. Requests and redirects to other hosts or to private or local network addresses are refused, as are methods other than GET and HEAD; ask the user to allow a host rather than retrying.\n\n" +
		"A UTF-8 body is returned as text and any other body as base64, as its encoding field says. Long bodies are cut off and marked truncated. Requests time out after 30 seconds unless timeout_ms is set."
)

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
	search, err := readTool(searchTool, searchDescription, research.searchWeb)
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
	request, err := tool.NewFunc(tool.FuncConfig{Name: requestTool, Description: requestDescription}, func(ctx context.Context, _ httpreq.Request) (wire.HTTPResponse, error) {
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
