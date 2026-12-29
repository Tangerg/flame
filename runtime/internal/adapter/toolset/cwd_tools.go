package toolset

import (
	"errors"
	"fmt"

	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/fs"
)

type cwdTools struct {
	readSearch []toolcontract.Tool
	edit       toolcontract.Tool
	applyPatch toolcontract.Tool
	close      func() error
}

func openCWDTools(cwd session.Workspace, files workspaceadapter.FileBrowser, ci CodeIntelligence, access *fileAccess) (_ cwdTools, err error) {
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
	readTool, err := newRuntimeReadTool(trackedReader{root: root, access: access, next: fsExec})
	if err != nil {
		return cwdTools{}, err
	}
	mutations := fileMutations{root: root, access: access, intelligence: ci, executor: fsExec}
	applyPatchTool, err := fs.NewApplyPatchTool(mutations)
	if err != nil {
		return cwdTools{}, fmt.Errorf("toolset: construct apply-patch tool: %w", err)
	}
	editTool, err := fs.NewEditTool(mutations)
	if err != nil {
		return cwdTools{}, fmt.Errorf("toolset: construct edit tool: %w", err)
	}

	applyPatch, err := mutations.tool(applyPatchTool, applyPatchCopy)
	if err != nil {
		return cwdTools{}, err
	}
	edit, err := mutations.tool(editTool, editCopy)
	if err != nil {
		return cwdTools{}, err
	}
	return cwdTools{
		readSearch: []toolcontract.Tool{
			readTool,
			withWorkspacePath(searchTools.glob, root),
			withWorkspacePath(searchTools.grep, root),
		},
		edit:       edit,
		applyPatch: applyPatch,
		close:      release,
	}, nil
}
