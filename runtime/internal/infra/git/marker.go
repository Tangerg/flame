package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/repository"
)

const (
	markerLinkPrefix = "gitdir: "
	maxMarkerBytes   = 1 << 20
)

func hasRepository(ctx context.Context, dir string) (bool, error) {
	marker, err := repository.Marker(dir)
	return err == nil && marker != "" && !leadsNowhere(ctx, marker), err
}

// Git words this case differently between releases, and fails with the same
// status as a repository it refuses. Only absence is judged here: anything else
// is left for Git to report.
func leadsNowhere(ctx context.Context, marker string) bool {
	directory := marker
	switch link, err := filesystem.At(marker).Read(ctx, maxMarkerBytes); {
	case err == nil:
		target, linked := strings.CutPrefix(strings.TrimRight(string(link), "\r\n"), markerLinkPrefix)
		if !linked || target == "" {
			return false
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(marker), target)
		}
		directory = target
	case !errors.Is(err, filesystem.ErrNotRegular):
		return false
	}
	_, err := os.Lstat(filepath.Join(directory, "HEAD"))
	return errors.Is(err, os.ErrNotExist)
}
