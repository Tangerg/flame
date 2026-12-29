package releasecatalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/Tangerg/frame/runtime/distribution"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/httpguard"
)

var (
	// ErrUnreachable reports that a catalog or an archive could not be fetched.
	ErrUnreachable = errors.New("release catalog: the publisher cannot be reached")
	// ErrArchive reports that what was fetched is not the published archive.
	ErrArchive = errors.New("release catalog: the download is not the published archive")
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

func catalogEndpoint(raw string) (httpguard.Endpoint, error) {
	endpoint, err := httpsEndpoint(raw)
	if err == nil && endpoint.HasQuery() {
		err = errors.New("release catalog URL cannot carry a query")
	}
	return endpoint, err
}

func httpsEndpoint(raw string) (httpguard.Endpoint, error) {
	endpoint, err := httpguard.ParseEndpoint(raw)
	if err != nil || !endpoint.Secure() || endpoint.HasFragment() || len(raw) > 4096 {
		return httpguard.Endpoint{}, errors.New("expected an HTTPS URL without credentials or fragment")
	}
	return endpoint, nil
}

func (c Client) open(ctx context.Context, endpoint httpguard.Endpoint, origin *httpguard.Origin) (io.ReadCloser, error) {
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
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
		return nil, fmt.Errorf("%w: http status %d", ErrUnreachable, response.StatusCode)
	}
	return download{response.Body}, nil
}

// A download that ends early did not reach us. Whoever stores it can fail too.
type download struct{ io.ReadCloser }

func (d download) Read(buffer []byte) (int, error) {
	count, err := d.ReadCloser.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		err = fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	return count, err
}

func (c Client) Download(ctx context.Context, source string, expected framevalue.Digest, destination io.Writer) error {
	endpoint, err := httpsEndpoint(source)
	if err != nil {
		return err
	}
	body, err := c.open(ctx, endpoint, nil)
	if err != nil {
		return err
	}
	defer body.Close()
	limit := distribution.DefaultLimits().MaxArchiveBytes
	hash := framevalue.NewDigester()
	size, err := io.Copy(io.MultiWriter(destination, hash), io.LimitReader(body, limit+1))
	if err != nil {
		return err
	}
	if size > limit {
		return fmt.Errorf("%w: it has more than %d bytes", ErrArchive, limit)
	}
	if hash.Digest() != expected {
		return fmt.Errorf("%w: its sha256 does not match", ErrArchive)
	}
	return ctx.Err()
}
