package workspace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
	work "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
)

const (
	taskCatalogDirectory = "task-worktrees"
	taskRecordSuffix     = ".json"
	taskPendingSuffix    = ".next"
	taskIDBytes          = 16
)

type TaskWorktrees struct {
	root string
	*taskWriter
	toolDirs []string
}

func NewTaskWorktrees(ctx context.Context, dataDirectory, writerExecutable, writerBackend string, backend git.Workspace, toolDirs []string) (*TaskWorktrees, error) {
	canonical, err := filesystem.CanonicalPath(filepath.Join(dataDirectory, taskCatalogDirectory))
	if err != nil {
		return nil, err
	}
	writer, err := openTaskWriter(ctx, dataDirectory, writerExecutable, writerBackend, taskGit{Workspace: backend})
	if err != nil {
		return nil, err
	}
	return &TaskWorktrees{root: canonical, taskWriter: writer, toolDirs: toolDirs}, nil
}

type taskRecord struct {
	ID        string                  `json:"-"`
	Source    string                  `json:"source"`
	CommonDir string                  `json:"common"`
	Base      string                  `json:"base"`
	Setup     *work.TaskWorktreeSetup `json:"setup,omitzero"`
}

type taskCheckout struct {
	path   string
	record taskRecord
	writer *taskWriter
	git    taskGit
}

func taskRecordName(id string) string { return id + taskRecordSuffix }

func (b *TaskWorktrees) checkoutPath(id string) string { return filepath.Join(b.root, id) }

func (b *TaskWorktrees) CheckoutPath(id string) (string, error) {
	if !isTaskID(id) {
		return "", work.ErrTaskWorktreeNotFound
	}
	return b.checkoutPath(id), nil
}

func (b *TaskWorktrees) resolveTaskSource(ctx context.Context, path string) (string, string, error) {
	source, err := b.git.value(ctx, path, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", errors.Join(work.ErrVCSUnavailable, err)
	}
	source, err = (filesystem.DirectoryResolver{}).ResolveExistingDir(source)
	if err != nil {
		return "", "", err
	}
	if _, inside := relativeInTree(source, b.root); inside {
		return "", "", fmt.Errorf("%w: task storage must be outside the source checkout", work.ErrTaskWorktreeInput)
	}
	common, err := b.git.commonDirectory(ctx, source)
	return source, common, err
}

func newTaskID() (string, error) {
	var key [taskIDBytes]byte
	if _, err := rand.Read(key[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(key[:]), nil
}

func (b *TaskWorktrees) List(ctx context.Context) ([]work.TaskWorktree, error) {
	entries, err := os.ReadDir(b.root)
	if errors.Is(err, os.ErrNotExist) {
		return []work.TaskWorktree{}, nil
	}
	if err != nil {
		return nil, err
	}
	tasks := make([]work.TaskWorktree, 0, len(entries))
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id, record := strings.CutSuffix(entry.Name(), taskRecordSuffix)
		if entry.IsDir() || !record {
			continue
		}
		checkout, err := b.openCheckout(id)
		if errors.Is(err, work.ErrTaskWorktreeNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		task, err := checkout.Inspect(ctx)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, nil
}

func (b *TaskWorktrees) OpenCheckout(id string) (work.TaskCheckout, error) {
	checkout, err := b.openCheckout(id)
	if err != nil {
		return nil, err
	}
	return checkout, nil
}

func (b *TaskWorktrees) openCheckout(id string) (*taskCheckout, error) {
	path, err := b.CheckoutPath(id)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(b.root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, work.ErrTaskWorktreeNotFound
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := root.Open(taskRecordName(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, work.ErrTaskWorktreeNotFound
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	record := taskRecord{ID: id}
	if err := json.UnmarshalRead(file, &record, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("workspace: decode task worktree record: %w", err)
	}
	if !filepath.IsAbs(record.Source) || !filepath.IsAbs(record.CommonDir) || !validTaskSHA(record.Base) {
		return nil, errors.New("workspace: invalid task worktree record")
	}
	return &taskCheckout{path: path, record: record, writer: b.taskWriter, git: b.git}, nil
}

func (t *taskCheckout) SourcePath() string { return t.record.Source }

func (t *taskCheckout) Inspect(ctx context.Context) (work.TaskWorktree, error) {
	registration, err := t.checkoutRegistration(ctx)
	if err != nil {
		return work.TaskWorktree{}, err
	}
	return t.view(registration), nil
}

func (t *taskCheckout) view(registration *taskRegistration) work.TaskWorktree {
	return work.TaskWorktree{
		ID: t.record.ID, Path: t.path, Source: t.record.Source, Base: t.record.Base,
		Setup: t.record.Setup, Available: registration != nil,
	}
}

type taskGit struct{ git.Workspace }

func (g taskGit) commonDirectory(ctx context.Context, path string) (string, error) {
	common, err := g.value(ctx, path, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	return (filesystem.DirectoryResolver{}).ResolveExistingDir(common)
}

func (g taskGit) value(ctx context.Context, path string, args ...string) (string, error) {
	raw, err := g.output(ctx, path, args...)
	return strings.TrimSuffix(string(raw), "\n"), err
}

func (g taskGit) output(ctx context.Context, path string, args ...string) ([]byte, error) {
	result, err := g.Command.At(ctx, path, args...)
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("workspace: git %s failed with exit %d: %s", args[0], result.ExitCode, strings.TrimSpace(result.Stderr))
	}
	return result.Stdout, nil
}

func writeTaskRecord(root *os.Root, record taskRecord) error {
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	return publishTaskFile(root, taskRecordName(record.ID), raw)
}

func publishTaskFile(root *os.Root, name string, raw []byte) error {
	pending := name + taskPendingSuffix
	file, err := root.OpenFile(pending, os.O_WRONLY|os.O_CREATE|os.O_EXCL, filesystem.PrivateFileMode)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(raw)
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return errors.Join(err, root.Remove(pending))
	}
	if err := root.Rename(pending, name); err != nil {
		return errors.Join(err, root.Remove(pending))
	}
	entry, err := root.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(entry.Sync(), entry.Close())
}

func isTaskID(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == taskIDBytes && value == strings.ToLower(value)
}

func validTaskSHA(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && (len(decoded) == 20 || len(decoded) == 32)
}
