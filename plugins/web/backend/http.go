package main

import (
	"context"
	"errors"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/tools/httpreq"
)

type requests struct{ client *httpreq.Client }

const (
	refusalFetchNotConfigured  = "fetch_not_configured"
	refusalHostUnreachable     = "host_unreachable"
	refusalHTTPUnconfigured    = "http_unconfigured"
	refusalRequestRejected     = "request_rejected"
	refusalResponseTooLarge    = "response_too_large"
	refusalSearchNotConfigured = "search_not_configured"
)

func newRequests(config httpreq.ClientConfig) (*requests, error) {
	if len(config.AllowedHosts) == 0 {
		return new(requests), nil
	}
	client, err := httpreq.NewClient(config)
	if err != nil {
		return nil, err
	}
	return &requests{client: client}, nil
}

func (r *requests) send(ctx context.Context, request httpreq.Request) (httpreq.Response, error) {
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
