package main

import (
	"context"
	"errors"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	"github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/tools/httpreq"
)

type requests struct {
	db     sqlite.Database
	client *httpreq.Client
}

const (
	refusalFetchNotConfigured  = "fetch_not_configured"
	refusalHostUnreachable     = "host_unreachable"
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

func (r *requests) execute(ctx context.Context, command frame.Invocation, request httpreq.Request) (httpreq.Response, error) {
	method, id, input := command.Member(), command.CommandID(), command.Input()
	prepared, err := pluginstorage.AdmitCommand[httpreq.Response](ctx, r.db, method, id, input, nil)
	if err != nil {
		return httpreq.Response{}, err
	}
	if !prepared.NewlyAdmitted() {
		return prepared.Replay()
	}
	response, callErr := r.perform(ctx, request)
	encoded, err := pluginsdk.EncodeReply(response, callErr, nil)
	if err != nil {
		return httpreq.Response{}, err
	}
	if err := prepared.SettleExternal(ctx, encoded, nil); err != nil {
		return httpreq.Response{}, err
	}
	return encoded.Decode()
}

func (r *requests) perform(ctx context.Context, request httpreq.Request) (httpreq.Response, error) {
	if r.client == nil {
		return httpreq.Response{}, &frame.Refusal{Code: refusalHTTPUnconfigured, Message: "web: configure http-allowed-hosts before making HTTP requests"}
	}
	response, err := r.client.Do(ctx, &request)
	if errors.Is(err, httpreq.ErrNotSent) {
		return httpreq.Response{}, unsentRefusal(err)
	}
	if err != nil {
		return httpreq.Response{}, err
	}
	return *response, nil
}

// The text of a connection error can name internal addresses, which are not for
// the model.
func unsentRefusal(cause error) *frame.Refusal {
	switch {
	case errors.Is(cause, httpreq.ErrAddressNotAllowed):
		return &frame.Refusal{Code: refusalRequestRejected, Message: httpreq.ErrAddressNotAllowed.Error()}
	case errors.Is(cause, httpreq.ErrNoConnection):
		return &frame.Refusal{Code: refusalHostUnreachable, Message: httpreq.ErrNoConnection.Error()}
	default:
		return &frame.Refusal{Code: refusalRequestRejected, Message: cause.Error()}
	}
}
