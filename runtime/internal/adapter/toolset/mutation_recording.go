package toolset

import (
	"context"

	"github.com/Tangerg/scope/tools/fs"
)

type mutationRecorderKey struct{}

// TrackFileMutations returns the acknowledged paths after the tool invocation finishes.
func TrackFileMutations(ctx context.Context) (context.Context, func() []string) {
	var paths []string
	return context.WithValue(ctx, mutationRecorderKey{}, &paths), func() []string {
		return cleanPathList(paths)
	}
}

type recordingExecutor struct{ *fs.LocalExecutor }

func (e recordingExecutor) Edit(ctx context.Context, request fs.EditRequest) (fs.EditResponse, error) {
	response, err := e.LocalExecutor.Edit(ctx, request)
	if err == nil {
		recordMutations(ctx, []string{request.Path})
	}
	return response, err
}

func (e recordingExecutor) ApplyPatch(ctx context.Context, request fs.ApplyPatchRequest) (fs.ApplyPatchResponse, error) {
	response, err := e.LocalExecutor.ApplyPatch(ctx, request)
	paths := make([]string, 0, len(response.Files)*2)
	for _, file := range response.Files {
		paths = append(paths, file.Path, file.MovedFrom)
	}
	// Scope reports acknowledged partial effects even when a later commit fails.
	recordMutations(ctx, paths)
	return response, err
}

func recordMutations(ctx context.Context, paths []string) {
	if recorded, ok := ctx.Value(mutationRecorderKey{}).(*[]string); ok {
		*recorded = append(*recorded, paths...)
	}
}
