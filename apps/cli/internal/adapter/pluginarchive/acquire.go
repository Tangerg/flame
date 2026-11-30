package pluginarchive

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/Tangerg/frame/distribution"
	"github.com/Tangerg/frame/value"
	"github.com/spf13/fileflow"
)

func Acquire(ctx context.Context, source, destination string, expected value.Digest) (_ string, err error) {
	if !filepath.IsAbs(destination) {
		return "", errors.New("plugin archive output must be an absolute local path")
	}
	destination = filepath.Clean(destination)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil || !archiveURL(request.URL) {
		return "", errors.New("plugin archive source must be an https URL without user information")
	}
	client := http.Client{
		Timeout: 5 * time.Minute,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 10 || !archiveURL(request.URL) {
				return errors.New("plugin archive redirect refused")
			}
			request.Header.Del("Referer")
			return nil
		},
	}
	response, err := client.Do(request)
	if err != nil {
		var requestError *url.Error
		if errors.As(err, &requestError) {
			err = requestError.Err
		}
		return "", fmt.Errorf("download plugin archive: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download plugin archive: http status %d", response.StatusCode)
	}
	staged, err := os.CreateTemp(filepath.Dir(destination), ".flame-plugin-*")
	if err != nil {
		return "", fmt.Errorf("stage plugin archive: %w", err)
	}
	defer func() {
		if cleanup := os.Remove(staged.Name()); cleanup != nil && !errors.Is(cleanup, os.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("remove plugin archive staging file: %w", cleanup))
		}
	}()
	if err := writeArchive(staged, response.Body, expected); err != nil {
		return "", fmt.Errorf("verify plugin archive: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	flow := fileflow.Flow{
		NoCreateDirs: true,
		FindAvailableName: func(path string) (string, error) {
			return "", &os.PathError{Op: "publish plugin archive", Path: path, Err: os.ErrExist}
		},
	}
	return flow.Rename(staged.Name(), destination)
}

func archiveURL(source *url.URL) bool {
	return source.Scheme == "https" && source.Hostname() != "" && source.User == nil
}

func writeArchive(staged *os.File, source io.Reader, expected value.Digest) (err error) {
	defer func() { err = errors.Join(err, staged.Close()) }()
	limit := distribution.DefaultLimits().MaxArchiveBytes
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(staged, hash), io.LimitReader(source, limit+1))
	if err != nil {
		return err
	}
	if size > limit {
		return fmt.Errorf("archive exceeds %d bytes", limit)
	}
	if value.DigestOf([sha256.Size]byte(hash.Sum(nil))) != expected {
		return errors.New("archive sha256 does not match the expected checksum")
	}
	return staged.Sync()
}
