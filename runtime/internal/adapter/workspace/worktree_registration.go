package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/repository"
)

const (
	gitWorktreeRegistrations = "worktrees"
	gitWorktreeBacklink      = "gitdir"
	taskCustody              = "flame-task-id"
)

// Nothing names the checkout until its record is published. A leftover at its
// path belongs to a stopped attempt at the same write, and a failure leaves nothing.
func (g taskGit) addCheckout(ctx context.Context, path string, record taskRecord, tree string) (taskRecord, error) {
	if err := os.RemoveAll(path); err != nil {
		return taskRecord{}, err
	}
	// Force replaces the registration that a stopped attempt left at this path.
	if _, err := g.Output(ctx, record.CommonDir, "worktree", "add", "--force", "--force", "--detach", "--quiet", "--no-checkout", "--", path, record.Base); err != nil {
		return taskRecord{}, errors.Join(workspace.ErrVCSUnavailable, err)
	}
	// HEAD keeps the approved commit while the files come from the prepared tree.
	_, err := g.Output(ctx, path, "read-tree", "--reset", "-u", tree)
	if err == nil {
		err = g.stampCustody(ctx, path, record.ID)
	}
	if err == nil {
		record.WorkspaceID, err = directoryid.Of(path)
	}
	if err != nil {
		_, removeErr := g.Output(ctx, record.CommonDir, "worktree", "remove", "--force", "--force", "--", path)
		return taskRecord{}, errors.Join(workspace.ErrVCSUnavailable, err, removeErr)
	}
	return record, nil
}

func (g taskGit) stampCustody(ctx context.Context, checkout, id string) error {
	refs, err := g.checkoutRefs(ctx, checkout)
	if err != nil {
		return err
	}
	if !isLinkedGitDirectory(refs.GitDir) {
		return workspace.ErrTaskWorktreeChanged
	}
	// Git removes the registration and its custody stamp together. A new
	// checkout can reuse both the working path and Git's registration name.
	if err := os.WriteFile(filepath.Join(refs.GitDir, taskCustody), []byte(id), filesystem.PrivateFileMode); err != nil {
		return fmt.Errorf("workspace: record task worktree custody: %w", err)
	}
	return nil
}

type taskRegistration struct {
	directory string
	checkout  string
}

func (r taskRecord) registration() (*taskRegistration, error) {
	common, err := os.OpenRoot(r.CommonDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: open task Git registry: %w", workspace.ErrTaskWorktreeChanged, err)
	}
	defer common.Close()
	registry, err := common.Open(gitWorktreeRegistrations)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer registry.Close()
	entries, err := registry.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	registryPath := filepath.Join(r.CommonDir, gitWorktreeRegistrations)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		registration, err := r.registrationAt(filepath.Join(registryPath, entry.Name()))
		if err != nil || registration != nil {
			return registration, err
		}
	}
	return nil, nil
}

func (r taskRecord) registrationAt(path string) (*taskRegistration, error) {
	if !isLinkedGitDirectory(path) {
		return nil, nil
	}
	directory, err := os.OpenRoot(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	owner, err := directory.ReadFile(taskCustody)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("workspace: read task worktree custody: %w", err)
	}
	if string(owner) != r.ID {
		return nil, nil
	}
	backlink, err := directory.ReadFile(gitWorktreeBacklink)
	if err != nil {
		return nil, fmt.Errorf("workspace: read task Git registration: %w", err)
	}
	// Git retains this backlink when the checkout disappears.
	link := strings.TrimSuffix(string(backlink), "\n")
	if filepath.Base(link) != repository.MetadataDirectory {
		return nil, errors.New("workspace: invalid task Git registration backlink")
	}
	if !filepath.IsAbs(link) {
		link = filepath.Join(path, link)
	}
	return &taskRegistration{directory: path, checkout: filepath.Dir(link)}, nil
}

func isLinkedGitDirectory(path string) bool {
	return filepath.IsAbs(path) && filepath.Base(filepath.Dir(path)) == gitWorktreeRegistrations
}

func (r taskRecord) registrationForRelease(ctx context.Context, git taskGit, checkout string) (*taskRegistration, error) {
	refs, err := git.checkoutRefs(ctx, checkout)
	if errors.Is(err, os.ErrNotExist) {
		return r.registration()
	}
	if err != nil {
		return nil, err
	}
	registration, err := r.registrationAt(refs.GitDir)
	if err == nil && registration == nil {
		return nil, fmt.Errorf("%w: the task path belongs to another checkout or directory", workspace.ErrTaskWorktreeChanged)
	}
	return registration, err
}

func (t *taskCheckout) checkoutRegistration(ctx context.Context) (*taskRegistration, error) {
	refs, err := t.git.checkoutRefs(ctx, t.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	id, err := directoryid.Of(t.path)
	if err != nil {
		return nil, err
	}
	if id != t.record.WorkspaceID {
		return nil, nil
	}
	registration, err := t.record.registrationAt(refs.GitDir)
	if registration != nil && registration.checkout != t.path {
		return nil, nil
	}
	return registration, err
}

func (t *taskCheckout) PrepareRelease(ctx context.Context) ([]byte, error) {
	registration, err := t.record.registrationForRelease(ctx, t.git, t.path)
	if err != nil {
		return nil, err
	}
	write := releaseWrite{Change: t.change(workspace.Releasing, workspace.Released)}
	if registration != nil {
		if registration.checkout != t.path {
			return nil, fmt.Errorf("%w: Git moved the task worktree to %q", workspace.ErrTaskWorktreeChanged, registration.checkout)
		}
		write.Removal = &checkoutRemoval{GitDirectory: registration.directory, Checkout: registration.checkout, ExpectedHead: t.record.Base, WorkspaceID: t.record.WorkspaceID}
	}
	return encodeTaskPlan(writeRelease, write)
}

func (g taskGit) checkoutRefs(ctx context.Context, checkout string) (process.WorktreeRefs, error) {
	info, err := os.Lstat(checkout)
	if err != nil || !info.IsDir() {
		return process.WorktreeRefs{}, err
	}
	tree, err := g.Worktree(ctx, checkout)
	if err != nil || tree == nil || tree.Root != checkout {
		return process.WorktreeRefs{}, err
	}
	return tree.WorktreeRefs, nil
}
