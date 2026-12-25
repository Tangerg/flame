package workbenchdb

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"

	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/scope/httpguard"
)

func ForTargets(base string) func(settings.Runtime, string) (*workbench.Store, error) {
	return func(target settings.Runtime, storeNamespace string) (*workbench.Store, error) {
		storeDigest := directoryDigest(storeNamespace)
		endpoint, err := httpguard.ParseEndpoint(target.Endpoint)
		if err != nil {
			return nil, err
		}
		return OpenDirectory(filepath.Join(base, "targets", directoryDigest(endpoint.CanonicalBase()), storeDigest))
	}
}

func OpenDirectory(directory string) (*workbench.Store, error) {
	persistence, err := Open(directory)
	if err != nil {
		return nil, err
	}
	store, err := workbench.Open(persistence)
	if err != nil {
		return nil, unreadable(directory, err)
	}
	return store, nil
}

func directoryDigest(identity string) string {
	digest := sha256.Sum256([]byte(identity))
	return hex.EncodeToString(digest[:])
}
