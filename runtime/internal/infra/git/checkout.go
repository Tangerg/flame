package git

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"golang.org/x/sync/errgroup"
)

type Checkout struct {
	Root      string
	Head      string
	Reference string
	Refs      process.WorktreeRefs
}

func (c Checkout) Linked() bool { return c.Refs.GitDir != c.Refs.CommonDir }

// worktreeAt reads an absent repository from the marker's layout. Once a
// repository is there, every refusal by Git, such as unsafe ownership, is an error.
func (w Workspace) worktreeAt(ctx context.Context, dir string) (*process.Worktree, error) {
	if present, err := hasRepository(dir); err != nil || !present {
		return nil, err
	}
	worktree, answer, err := w.Command.WorktreeAt(ctx, dir)
	if err == nil && string(answer.Stdout) == process.OutsideWorktree {
		return nil, nil
	}
	if _, err := readCommandOutput([]string{"rev-parse"}, answer, err, process.UnbornExit); err != nil {
		return nil, err
	}
	return &worktree, nil
}

func (w Workspace) IsRepo(ctx context.Context, dir string) (bool, error) {
	worktree, err := w.worktreeAt(ctx, dir)
	return worktree != nil, err
}

func (w Workspace) WorktreeRoot(ctx context.Context, dir string) (string, error) {
	worktree, err := w.worktreeAt(ctx, dir)
	if err != nil || worktree == nil {
		return "", err
	}
	return (filesystem.DirectoryResolver{}).ResolveExistingDir(worktree.Root)
}

func (w Workspace) Checkout(ctx context.Context, dir string) (*Checkout, error) {
	if present, err := hasRepository(dir); err != nil || !present {
		return nil, err
	}
	// Git resolves the HEAD target and object together for each worktree.
	var raw []byte
	var listing errgroup.Group
	listing.Go(func() (err error) {
		raw, err = w.run(ctx, dir, "worktree", "list", "--porcelain", "-z")
		return err
	})
	worktree, err := w.worktreeAt(ctx, dir)
	listErr := listing.Wait()
	if err != nil || worktree == nil {
		return nil, err
	}
	if listErr != nil {
		return nil, listErr
	}
	root, err := (filesystem.DirectoryResolver{}).ResolveExistingDir(worktree.Root)
	if err != nil {
		return nil, err
	}
	gitDir, err := resolveMetadata(worktree.GitDir)
	if err != nil {
		return nil, err
	}
	commonDir, err := resolveMetadata(worktree.CommonDir)
	if err != nil {
		return nil, err
	}
	checkout := &Checkout{Root: root, Refs: process.WorktreeRefs{GitDir: gitDir, CommonDir: commonDir}}
	// The first entry owns the common Git directory. Its listed path can be
	// the metadata directory when the primary checkout stores Git separately.
	primary := true
	linked := checkout.Linked()
	for entry := range bytes.SplitSeq(raw, []byte{0, 0}) {
		path, fields, _ := bytes.Cut(entry, []byte{0})
		selected := primary && !linked || !primary && linked && string(path) == "worktree "+root
		primary = false
		if !selected {
			continue
		}
		for field := range bytes.SplitSeq(fields, []byte{0}) {
			name, value, _ := strings.Cut(string(field), " ")
			switch name {
			case "HEAD":
				if strings.Trim(value, "0") != "" {
					checkout.Head = value
				}
			case "branch":
				checkout.Reference = value
			}
		}
		return checkout, nil
	}
	return nil, fmt.Errorf("git: %q is missing from the worktree list", root)
}

type Upstream struct {
	Branch string
	URL    string
}

// Tracking information describes a checkout. It is independent of the local
// branch and trees that authorize a write.
func (w Workspace) Upstream(ctx context.Context, root, reference, head string) (Upstream, error) {
	if reference == "" || head == "" {
		return Upstream{}, nil
	}
	const format = "--format=%(refname)%09%(objectname)%09%(upstream:remotename)%09%(upstream:remoteref)"
	raw, err := w.run(ctx, root, "for-each-ref", format, "--", reference)
	if err != nil {
		return Upstream{}, err
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(string(raw), "\n"), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 4 || fields[0] != reference || fields[1] != head {
			continue
		}
		remote := fields[2]
		branch, tracked := strings.CutPrefix(fields[3], "refs/heads/")
		if remote == "" || remote == "." || !tracked || branch == "" {
			return Upstream{}, nil
		}
		output, err := w.runAllowingExitCode(ctx, root, 2, "remote", "get-url", "--", remote)
		if err != nil {
			return Upstream{}, err
		}
		if remoteURL := publicRemoteURL(strings.TrimSuffix(string(output), "\n")); remoteURL != "" {
			return Upstream{Branch: branch, URL: remoteURL}, nil
		}
		return Upstream{}, nil
	}
	return Upstream{}, nil
}

func publicRemoteURL(value string) string {
	if !strings.Contains(value, "://") {
		address, path, scp := strings.Cut(value, ":")
		if !scp || strings.ContainsAny(address, "/\\") {
			return ""
		}
		value = "ssh://" + address + "/" + strings.TrimPrefix(path, "/")
	}
	remote, err := url.Parse(value)
	if err != nil || remote.Hostname() == "" || remote.Path == "" || remote.Path == "/" {
		return ""
	}
	switch remote.Scheme {
	case "https", "http", "ssh", "git":
		// Remote credentials belong to Git and must never be projected by the Runtime.
		return (&url.URL{Scheme: remote.Scheme, Host: remote.Host, Path: remote.Path}).String()
	default:
		return ""
	}
}

func resolveMetadata(directory string) (string, error) {
	resolved, err := filesystem.ResolvePath("", directory)
	if err != nil {
		return "", fmt.Errorf("resolve git directory: %w", err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("stat git directory: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("git directory %q is not a directory", resolved)
	}
	return resolved, nil
}
