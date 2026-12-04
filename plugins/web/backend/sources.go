package main

import (
	"context"
	"errors"
	"net/http"
	"time"

	framecall "github.com/Tangerg/frame/sdk/go/call"

	"github.com/Tangerg/scope/httpguard"
	"github.com/Tangerg/scope/tools/web"
	"github.com/Tangerg/scope/tools/web/jina"
	"github.com/Tangerg/scope/tools/web/tavily"
)

const maxProviderResponseBytes int64 = 8 << 20

var errProviderResponseTooLarge = errors.New("web: provider response exceeds eight MiB")

const providerTimeout = 30 * time.Second

func newProviderHTTPClient() *http.Client {
	client := httpguard.FrameLimit{MaxBytes: maxProviderResponseBytes, TooLarge: errProviderResponseTooLarge}.Client()
	client.Timeout = providerTimeout
	return client
}

type sourceFailure struct {
	operation string
	cause     error
}

func (e *sourceFailure) Error() string { return "web: " + e.operation + " provider request failed" }
func (e *sourceFailure) Unwrap() error { return e.cause }

func jinaSource(ctx context.Context, key apiKey, httpClient *http.Client) (fetchPage, error) {
	if !key.configured() {
		return func(context.Context, *web.FetchRequest) (string, error) {
			return "", &framecall.Refusal{Code: refusalFetchNotConfigured, Message: "web: Jina Reader credentials are not configured"}
		}, nil
	}
	client, err := jina.NewClient(ctx, jina.Config{APIKey: key.value, HTTPClient: httpClient})
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, input *web.FetchRequest) (string, error) {
		content, err := client.Fetch(ctx, input)
		if err != nil {
			return "", &sourceFailure{operation: "fetch", cause: err}
		}
		return content, nil
	}, nil
}

func tavilySource(ctx context.Context, key apiKey, httpClient *http.Client) (searchWeb, error) {
	if !key.configured() {
		return func(context.Context, *web.SearchRequest) ([]*web.SearchResult, error) {
			return nil, &framecall.Refusal{Code: refusalSearchNotConfigured, Message: "web: Tavily credentials are not configured"}
		}, nil
	}
	client, err := tavily.NewClient(ctx, tavily.Config{APIKey: key.value, HTTPClient: httpClient})
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, input *web.SearchRequest) ([]*web.SearchResult, error) {
		results, err := client.Search(ctx, input)
		if err != nil {
			return nil, &sourceFailure{operation: "search", cause: err}
		}
		return results, nil
	}, nil
}
