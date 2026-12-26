package bootstrap

import (
	"context"
	"crypto/sha256"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func buildIDFromFile(ctx context.Context, path string) (string, error) {
	file, err := filesystem.At(path).Open(filesystem.AnySize)
	if err != nil {
		return "", fmt.Errorf("bootstrap: open executable for build identity: %w", err)
	}
	defer file.Close()
	hash := sha256.New()
	if err := file.CopyTo(ctx, hash); err != nil {
		return "", fmt.Errorf("bootstrap: hash executable for build identity: %w", err)
	}
	return runs.BuildFromSHA256([sha256.Size]byte(hash.Sum(nil))).String(), nil
}

func nativeBackendID(ctx context.Context, path string) (string, error) {
	build, err := buildIDFromFile(ctx, path)
	if err != nil {
		return "", err
	}
	return identity.DigestStrings(path, build).String(), nil
}
