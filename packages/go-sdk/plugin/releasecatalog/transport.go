package releasecatalog

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/httporigin"
	"github.com/Tangerg/frame/distribution"
	"github.com/Tangerg/frame/value"
)

type Client struct {
	Transport http.RoundTripper
}

func CatalogURL(raw string) (string, error) {
	endpoint, err := catalogEndpoint(raw)
	if err != nil {
		return "", err
	}
	return endpoint.String(), nil
}

func catalogEndpoint(raw string) (httporigin.Endpoint, error) {
	endpoint, err := httpsEndpoint(raw)
	if err == nil && endpoint.HasQuery() {
		err = errors.New("release catalog URL cannot carry a query")
	}
	return endpoint, err
}

func httpsEndpoint(raw string) (httporigin.Endpoint, error) {
	endpoint, err := httporigin.ParseEndpoint(raw)
	if err != nil || !endpoint.Secure() || endpoint.HasFragment() || len(raw) > 4096 {
		return httporigin.Endpoint{}, errors.New("expected an HTTPS URL without credentials or fragment")
	}
	return endpoint, nil
}

func (c Client) open(ctx context.Context, endpoint httporigin.Endpoint, origin *httporigin.Origin) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{
		Transport: c.Transport,
		Timeout:   5 * time.Minute,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			target, err := httpsEndpoint(request.URL.String())
			if len(via) >= 10 || err != nil || origin != nil && (target.Origin() != *origin || target.HasQuery()) {
				return errors.New("release download redirect refused")
			}
			request.Header.Del("Referer")
			return nil
		},
	}
	response, err := client.Do(request)
	if err != nil {
		if failure, ok := errors.AsType[*url.Error](err); ok {
			err = failure.Err
		}
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
		return nil, fmt.Errorf("http status %d", response.StatusCode)
	}
	return response.Body, nil
}

func (c Client) Download(ctx context.Context, source string, expected value.Digest, destination io.Writer) error {
	endpoint, err := httpsEndpoint(source)
	if err != nil {
		return err
	}
	body, err := c.open(ctx, endpoint, nil)
	if err != nil {
		return fmt.Errorf("download plugin archive: %w", err)
	}
	defer body.Close()
	limit := distribution.DefaultLimits().MaxArchiveBytes
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(destination, hash), io.LimitReader(body, limit+1))
	if err != nil {
		return fmt.Errorf("read plugin archive: %w", err)
	}
	if size > limit {
		return fmt.Errorf("plugin archive exceeds %d bytes", limit)
	}
	if value.DigestOf([sha256.Size]byte(hash.Sum(nil))) != expected {
		return errors.New("archive sha256 does not match the expected checksum")
	}
	return ctx.Err()
}
