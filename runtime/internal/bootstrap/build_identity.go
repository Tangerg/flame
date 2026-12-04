package bootstrap

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func buildIDFromFile(path string) (string, error) {
	file, before, err := filesystem.OpenFile(path, 0)
	if err != nil {
		return "", fmt.Errorf("bootstrap: open executable for build identity: %w", err)
	}
	defer func() { _ = file.Close() }()
	return buildIDFromOpenedFile(path, file, before)
}

func buildIDFromOpenedFile(path string, file *os.File, before os.FileInfo) (string, error) {
	if file == nil || before == nil || before.Size() < 0 || before.Size() == math.MaxInt64 {
		return "", errors.New("bootstrap: executable metadata cannot be hashed safely")
	}
	hash := sha256.New()
	written, err := io.CopyN(hash, file, before.Size()+1)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("bootstrap: hash executable for build identity: %w", err)
	}
	if written != before.Size() {
		return "", errors.New("bootstrap: executable size changed while hashing build identity")
	}
	if err := filesystem.VerifyPathVersion(file, before, path); err != nil {
		return "", fmt.Errorf("bootstrap: executable changed while hashing build identity: %w", err)
	}
	var digest [sha256.Size]byte
	copy(digest[:], hash.Sum(nil))
	return runs.BuildFromSHA256(digest).String(), nil
}

func nativeBackendID(paths ...string) (string, error) {
	var selection strings.Builder
	for _, path := range paths {
		build, err := buildIDFromFile(path)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&selection, "%q %s\n", path, build)
	}
	return framevalue.Hash([]byte(selection.String())).String(), nil
}
