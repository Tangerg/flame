package main

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/workbenchdb"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/packages/go-sdk/httporigin"
)

func workbenchFactory(base string) func(settings.Runtime, string) (*workbench.Store, error) {
	return func(target settings.Runtime, storeNamespace string) (*workbench.Store, error) {
		storeDigest := directoryDigest(storeNamespace)
		if target.Mode == settings.RuntimeEmbedded {
			return openWorkbenchDirectory(filepath.Join(base, "stores", storeDigest))
		}
		endpoint, err := httporigin.ParseEndpoint(target.Endpoint)
		if err != nil {
			return nil, err
		}
		return openWorkbenchDirectory(filepath.Join(base, "targets", directoryDigest(endpoint.CanonicalBase()), storeDigest))
	}
}

func openWorkbenchDirectory(directory string) (*workbench.Store, error) {
	persistence, err := workbenchdb.Open(directory)
	if err != nil {
		return nil, err
	}
	return workbench.Open(persistence)
}

func directoryDigest(identity string) string {
	digest := sha256.Sum256([]byte(identity))
	return hex.EncodeToString(digest[:])
}
