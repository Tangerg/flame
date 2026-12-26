// Package localstate keeps on this machine what the CLI must not lose about its
// work with a Runtime.
package localstate

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"

	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/scope/httpguard"
)

// Root holds a directory for every Runtime store that the user has worked with.
type Root string

// open includes the endpoint, because a server can claim any scope.
func (r Root) open(target settings.Runtime, scope, name, content string) (folder, error) {
	endpoint, err := httpguard.ParseEndpoint(target.Endpoint)
	if err != nil {
		return folder{}, err
	}
	return openFolder(filepath.Join(string(r), "targets", digest(endpoint.CanonicalBase()), digest(scope), name), content)
}

func digest(identity string) string {
	sum := sha256.Sum256([]byte(identity))
	return hex.EncodeToString(sum[:])
}
