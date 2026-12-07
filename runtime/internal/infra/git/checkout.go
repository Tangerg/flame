package git

import (
	"bytes"
	"context"
	"fmt"
	"strings"
)

type Checkout struct {
	Root      string
	Head      string
	Reference string
	Linked    bool
}

func (w Workspace) Checkout(ctx context.Context, dir string) (*Checkout, error) {
	repository, err := w.IsRepo(ctx, dir)
	if err != nil || !repository {
		return nil, err
	}
	root, err := w.run(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	return w.WorktreeAt(ctx, strings.TrimSuffix(string(root), "\n"))
}

func (w Workspace) WorktreeAt(ctx context.Context, root string) (*Checkout, error) {
	raw, err := w.run(ctx, root, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	// Git lists the primary worktree first, even when invoked in a linked checkout.
	linked := false
	for entry := range bytes.SplitSeq(raw, []byte{0, 0}) {
		path, fields, _ := bytes.Cut(entry, []byte{0})
		if string(path) != "worktree "+root {
			linked = true
			continue
		}
		checkout := &Checkout{Root: root, Linked: linked}
		for field := range bytes.SplitSeq(fields, []byte{0}) {
			name, value, _ := strings.Cut(string(field), " ")
			switch name {
			case "HEAD":
				checkout.Head = value
			case "branch":
				checkout.Reference = value
			}
		}
		return checkout, nil
	}
	return nil, fmt.Errorf("git: %q is missing from the worktree list", root)
}
