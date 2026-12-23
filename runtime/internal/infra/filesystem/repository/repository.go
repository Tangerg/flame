package repository

import (
	"path/filepath"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/infra/git"
)

// Root is the directory that carries the closest Git marker, or cwd itself.
func Root(cwd string) (string, error) {
	marker, err := git.FindMarker(cwd)
	if err != nil {
		return "", err
	}
	if marker == "" {
		return filepath.Clean(cwd), nil
	}
	return filepath.Dir(marker), nil
}

func Chain(cwd, root string) []string {
	if cwd == root {
		return []string{cwd}
	}
	var chain []string
	current := cwd
	for current != root {
		chain = append(chain, current)
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	chain = append(chain, root)
	slices.Reverse(chain)
	return chain
}
