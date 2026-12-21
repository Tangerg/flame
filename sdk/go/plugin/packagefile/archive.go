package packagefile

import (
	"bytes"
	"context"
	"path/filepath"

	"github.com/Tangerg/frame/runtime/distribution"
)

// Archive packages an already-built release on the client. Frame verifies
// the declared inventory and owns the deterministic archive encoding.
func Archive(ctx context.Context, directory string) ([]byte, error) {
	manifest, err := distribution.ReadSourceManifest(filepath.Join(directory, distribution.ManifestName), distribution.DefaultLimits().MaxManifestBytes)
	if err != nil {
		return nil, err
	}
	var archive bytes.Buffer
	if _, err := distribution.Build(ctx, directory, manifest, &archive); err != nil {
		return nil, err
	}
	return archive.Bytes(), nil
}
