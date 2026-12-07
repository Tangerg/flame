package workspace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	work "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/sdk/go/filesystem"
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
	source, err := b.git.WorktreeRoot(ctx, path)
	if err != nil {
		return "", "", errors.Join(work.ErrVCSUnavailable, err)
	}
	if source == "" {
		return "", "", work.ErrVCSUnavailable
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

func (b *TaskWorktrees) List(ctx context.Context, scope work.TaskWorktreeCatalogScope) (work.TaskWorktreeCatalog, error) {
	var catalog work.TaskWorktreeCatalog
	var checkoutRoot string
	if scope.Workspace != nil {
		root, err := b.git.WorktreeRoot(ctx, *scope.Workspace)
		if err != nil {
			return catalog, err
		}
		checkoutRoot = root
	}
	records, err := b.taskRecords(ctx)
	if err != nil {
		return catalog, err
	}
	catalog.Source = checkoutRoot
	if scope.Source != nil {
		catalog.Source = *scope.Source
	}
	sources := make(map[string]struct{})
	for _, record := range records {
		sources[record.Source] = struct{}{}
		if b.checkoutPath(record.ID) == checkoutRoot {
			catalog.Source = record.Source
		}
	}
	catalog.Sources = slices.Sorted(maps.Keys(sources))
	scoped := scope.Workspace != nil || scope.Source != nil
	for _, record := range records {
		if scoped && record.Source != catalog.Source {
			continue
		}
		if err := ctx.Err(); err != nil {
			return work.TaskWorktreeCatalog{}, err
		}
		task, err := b.checkout(record).Inspect(ctx)
		if err != nil {
			return work.TaskWorktreeCatalog{}, err
		}
		catalog.Tasks = append(catalog.Tasks, task)
	}
	return catalog, nil
}

func (b *TaskWorktrees) taskRecords(ctx context.Context) ([]taskRecord, error) {
	root, err := os.OpenRoot(b.root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	records := make([]taskRecord, 0, len(entries))
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id, record := strings.CutSuffix(entry.Name(), taskRecordSuffix)
		if entry.IsDir() || !record || !isTaskID(id) {
			continue
		}
		task, err := readTaskRecord(root, id)
		if errors.Is(err, work.ErrTaskWorktreeNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		records = append(records, task)
	}
	return records, nil
}

func (b *TaskWorktrees) OpenCheckout(id string) (work.TaskCheckout, error) {
	checkout, err := b.openCheckout(id)
	if err != nil {
		return nil, err
	}
	return checkout, nil
}

func (b *TaskWorktrees) openCheckout(id string) (*taskCheckout, error) {
	if !isTaskID(id) {
		return nil, work.ErrTaskWorktreeNotFound
	}
	root, err := os.OpenRoot(b.root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, work.ErrTaskWorktreeNotFound
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	record, err := readTaskRecord(root, id)
	if err != nil {
		return nil, err
	}
	return b.checkout(record), nil
}

func readTaskRecord(root *os.Root, id string) (taskRecord, error) {
	file, err := root.Open(taskRecordName(id))
	if errors.Is(err, os.ErrNotExist) {
		return taskRecord{}, work.ErrTaskWorktreeNotFound
	}
	if err != nil {
		return taskRecord{}, err
	}
	defer file.Close()
	record := taskRecord{ID: id}
	if err := json.UnmarshalRead(file, &record, json.RejectUnknownMembers(true)); err != nil {
		return taskRecord{}, fmt.Errorf("workspace: decode task worktree record: %w", err)
	}
	if !filepath.IsAbs(record.Source) || !filepath.IsAbs(record.CommonDir) || !validTaskSHA(record.Base) {
		return taskRecord{}, errors.New("workspace: invalid task worktree record")
	}
	return record, nil
}

func (b *TaskWorktrees) checkout(record taskRecord) *taskCheckout {
	return &taskCheckout{path: b.checkoutPath(record.ID), record: record, writer: b.taskWriter, git: b.git}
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
