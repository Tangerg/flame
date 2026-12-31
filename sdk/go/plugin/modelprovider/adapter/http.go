package adapter

import (
	"errors"
	"net/http"

	"github.com/Tangerg/scope/httpguard"
)

const maxModelResponseFrameBytes int64 = 64 << 20

var (
	errModelResponseFrameTooLarge = errors.New("model: response frame too large")
	errModelExchangeRedirect      = errors.New("model: provider redirected the exchange")
)

func newModelHTTPClient(fixed bool) *http.Client {
	client := httpguard.FrameLimit{MaxBytes: maxModelResponseFrameBytes, TooLarge: errModelResponseFrameTooLarge}.Client()
	client.CheckRedirect = func(_ *http.Request, via []*http.Request) error {
		// A redirect can change the method, but the original exchange still owns one attempt.
		if fixed || via[0].Method == http.MethodPost {
			return errModelExchangeRedirect
		}
		return nil
	}
	return client
}
