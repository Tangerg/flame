package toolset

import (
	"errors"
	"fmt"
	"os"

	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/keylock"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/fs"
)

type cwdTools struct {
	readSearch []toolcontract.Tool
	edit       toolcontract.Tool
	applyPatch toolcontract.Tool
	close      func() error
}

func openCWDTools(cwd session.Workspace, files workspaceadapter.FileBrowser, ci CodeIntelligence, tracker *readTracker, locker *keylock.Set) (_ cwdTools, err error) {
	root, fsExec, release, err := openFilesystem(cwd)
	if err != nil {
		return cwdTools{}, fmt.Errorf("toolset: construct filesystem executor: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, release())
		}
	}()
	searchTools := newRuntimeSearchTools(cwd, files)
	var reader fs.Reader = fsExec
	if tracker != nil {
		reader = trackedReader{next: fsExec, tracker: tracker, root: root}
	}
	readTool, err := newRuntimeReadTool(reader)
	if err != nil {
		return cwdTools{}, err
	}
	mutations := recordingExecutor{LocalExecutor: fsExec}
	applyPatchTool, err := fs.NewApplyPatchTool(mutations)
	if err != nil {
		return cwdTools{}, fmt.Errorf("toolset: construct apply-patch tool: %w", err)
	}
	editTool, err := fs.NewEditTool(mutations)
	if err != nil {
		return cwdTools{}, fmt.Errorf("toolset: construct edit tool: %w", err)
	}

	describedApplyPatch, err := describe(applyPatchTool, applyPatchCopy)
	if err != nil {
		return cwdTools{}, err
	}
	describedEdit, err := describe(editTool, editCopy)
	if err != nil {
		return cwdTools{}, err
	}

	// Guard order matters, innermost to outermost: format, diagnostics,
	// read/staleness, per-path lock, path guard.
	applyPatch := guardedMutation(describedApplyPatch, ci, tracker, locker, root, fsExec)
	edit := guardedMutation(describedEdit, ci, tracker, locker, root, fsExec)

	families := cwdTools{
		readSearch: []toolcontract.Tool{
			withPathLock(readTool, readPath, locker, root),
			withWorkspacePath(searchTools.glob, root),
			withWorkspacePath(searchTools.grep, root),
		},
		edit:       edit,
		applyPatch: applyPatch,
		close:      release,
	}
	return families, nil
}

func guardedMutation(tool toolcontract.Tool, ci CodeIntelligence, tracker *readTracker, locker *keylock.Set, root *os.Root, executor *fs.LocalExecutor) toolcontract.Tool {
	paths := func(invocation toolcontract.Invocation) ([]string, error) { return mutationPaths(tool, invocation) }
	return withPathGuard(
		withPathLock(
			withMutationGuard(
				withCodeIntelligence(tool, ci, root, executor),
				tracker, root,
			), paths, locker, root,
		), root,
	)
}
