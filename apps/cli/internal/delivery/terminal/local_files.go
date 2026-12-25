package terminal

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/attachment"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/filesystem"
)

// LocalDirectory is the folder of this machine that flame works from.
type LocalDirectory struct {
	Path string
	// Named reports that the user chose it, so it holds for every session.
	Named bool
}

// localFiles finds the files of this machine that a draft can carry.
type localFiles struct {
	LocalDirectory
	// near reports that Runtime works on this machine too.
	near bool
	// workspace is where the draft is for.
	workspace func() string

	resolved string
	resolver *attachment.Resolver
}

// files looks in the workspace, or in the part of it that flame was started in.
func (l *localFiles) files() (*attachment.Resolver, error) {
	place := l.workspace()
	if l.resolver != nil && l.resolved == place {
		return l.resolver, nil
	}
	root := l.Path
	if root == "" || l.near && !l.Named && !inside(place, root) {
		root = place
	}
	found, err := attachment.New(root)
	if err != nil && root != l.Path {
		// The workspace can be gone while its conversation is still there.
		found, err = attachment.New(l.Path)
	}
	if err != nil {
		return nil, err
	}
	l.resolved, l.resolver = place, found
	return found, nil
}

// folder leaves the search to Runtime where it can, which knows what is ignored.
func (l *localFiles) folder() (fileFolder, error) {
	files, err := l.files()
	if err != nil {
		return fileFolder{}, err
	}
	switch root, place := files.Root(), l.workspace(); {
	case !l.near || !inside(place, root):
		return fileFolder{path: root}, nil
	case root == place:
		return fileFolder{workspace: place}, nil
	default:
		return fileFolder{workspace: place, path: root}, nil
	}
}

func inside(folder, path string) bool {
	contains, err := filesystem.ContainsPath(folder, path)
	return folder != "" && err == nil && contains
}

func (a *app) localFiles(place func() string) *localFiles {
	return &localFiles{LocalDirectory: a.localDirectory, near: a.runtime.OnThisMachine(), workspace: place}
}

func (a *app) listFileNames(ctx context.Context, folder fileFolder) (workspace.FileNames, error) {
	if folder.workspace != "" {
		return a.runtime.FileNames(ctx, folder.workspace, folder.path)
	}
	files, err := attachment.New(folder.path)
	if err != nil {
		return workspace.FileNames{}, err
	}
	return files.Names(ctx)
}
