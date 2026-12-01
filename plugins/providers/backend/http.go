package main

import (
	"errors"
	"net/http"

	"github.com/Tangerg/flame/packages/go-sdk/httpresponse"
)

const maxModelResponseFrameBytes int64 = 64 << 20

var (
	errModelResponseFrameTooLarge = errors.New("model: response frame too large")
	errModelExchangeRedirect      = errors.New("model: provider redirected the exchange")
)

func newModelHTTPClient() *http.Client {
	client := httpresponse.NewClient(maxModelResponseFrameBytes, errModelResponseFrameTooLarge)
	client.CheckRedirect = func(_ *http.Request, via []*http.Request) error {
		// A redirect can change the method, but the original exchange still owns one attempt.
		if via[0].Method == http.MethodPost {
			return errModelExchangeRedirect
		}
		return nil
	}
	return client
}
