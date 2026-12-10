package main

import (
	"context"
	"errors"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/frame/sdk/go/sqlite"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/tools/httpreq"
)

type requests struct {
	db     sqlite.Database
	client *httpreq.Client
}

const (
	refusalFetchNotConfigured  = "fetch_not_configured"
	refusalHTTPUnconfigured    = "http_unconfigured"
	refusalRequestRejected     = "request_rejected"
	refusalResponseTooLarge    = "response_too_large"
	refusalSearchNotConfigured = "search_not_configured"
)

func newRequests(db sqlite.Database, config httpreq.ClientConfig) (*requests, error) {
	if !db.Valid() {
		return nil, errors.New("web: request storage is required")
	}
	r := &requests{db: db}
	if len(config.AllowedHosts) == 0 {
		return r, nil
	}
	client, err := httpreq.NewClient(config)
	if err != nil {
		return nil, err
	}
	r.client = client
	return r, nil
}

func (r *requests) execute(ctx context.Context, method, id string, input framevalue.JSON) (httpreq.Response, error) {
	prepared, reply, err := pluginstorage.AdmitCommand(ctx, r.db, method, id, input, nil)
	if err != nil {
		return httpreq.Response{}, err
	}
	if prepared == nil {
		return pluginmcp.DecodeReply[httpreq.Response](reply)
	}
	if !prepared.NewlyAdmitted() {
		return httpreq.Response{}, pluginstorage.ErrCommandUnconfirmed
	}
	response, callErr := r.perform(ctx, input)
	encoded, err := pluginmcp.EncodeReply(response, callErr, nil)
	if err != nil {
		return httpreq.Response{}, err
	}
	if err := prepared.SettleExternal(ctx, encoded.Bytes(), nil); err != nil {
		return httpreq.Response{}, err
	}
	return pluginmcp.DecodeReply[httpreq.Response](encoded.Bytes())
}

// perform refuses only a request the client never sent; any later failure may
// follow an effect at the server and stays unconfirmed.
func (r *requests) perform(ctx context.Context, input framevalue.JSON) (httpreq.Response, error) {
	if r.client == nil {
		return httpreq.Response{}, &framecall.Refusal{Code: refusalHTTPUnconfigured, Message: "web: configure http-allowed-hosts before making HTTP requests"}
	}
	var request httpreq.Request
	if err := input.Decode(&request); err != nil {
		return httpreq.Response{}, &framecall.Refusal{Code: pluginmcp.InvalidInputCode, Message: "web: invalid HTTP request"}
	}
	response, err := r.client.Do(ctx, &request)
	if errors.Is(err, httpreq.ErrNotSent) {
		return httpreq.Response{}, &framecall.Refusal{Code: refusalRequestRejected, Message: err.Error()}
	}
	if err != nil {
		return httpreq.Response{}, err
	}
	return *response, nil
}

func (r *requests) receipt(ctx context.Context, input pluginmcp.ReceiptRequest) (pluginsdk.ToolReceipt, error) {
	receipt, err := pluginstorage.ReadReceipt(ctx, r.db, input)
	if err != nil || !receipt.Found {
		return pluginsdk.ToolReceipt{}, err
	}
	result, err := pluginmcp.DecodeReply[httpreq.Response](receipt.Reply)
	return pluginsdk.ToolReceiptFrom(result, err, pluginsdk.RefusedToolFailure)
}
