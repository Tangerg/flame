package toolset

import (
	"context"
	"slices"

	"github.com/Tangerg/scope/tools/fs"
)

type mutationRecorderKey struct{}

// TrackFileMutations returns the acknowledged paths after the tool invocation finishes.
func TrackFileMutations(ctx context.Context) (context.Context, func() []string) {
	var paths []string
	return context.WithValue(ctx, mutationRecorderKey{}, &paths), func() []string {
		slices.Sort(paths)
		return slices.Compact(paths)
	}
}

func (m fileMutations) Edit(ctx context.Context, request fs.EditRequest) (fs.EditResponse, error) {
	response, err := m.executor.Edit(ctx, request)
	if response.Replacements > 0 {
		recordMutations(ctx, request.Path)
	}
	return response, err
}

func (m fileMutations) ApplyPatch(ctx context.Context, request fs.ApplyPatchRequest) (fs.ApplyPatchResponse, error) {
	response, err := m.executor.ApplyPatch(ctx, request)
	// Scope reports acknowledged partial effects even when a later commit fails.
	for _, file := range response.Files {
		recordMutations(ctx, file.Path, file.MovedFrom)
	}
	return response, err
}

func recordMutations(ctx context.Context, paths ...string) {
	recorded, ok := ctx.Value(mutationRecorderKey{}).(*[]string)
	if !ok {
		return
	}
	for _, path := range paths {
		if path != "" {
			*recorded = append(*recorded, path)
		}
	}
}
