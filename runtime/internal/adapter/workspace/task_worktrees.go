package workspace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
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

func NewTaskWorktrees(ctx context.Context, dataDirectory, writerExecutable string, backend git.Workspace, toolDirs []string) (*TaskWorktrees, error) {
	canonical, err := filesystem.CanonicalPath(filepath.Join(dataDirectory, taskCatalogDirectory))
	if err != nil {
		return nil, err
	}
	writer, err := openTaskWriter(ctx, dataDirectory, writerExecutable, taskGit{Workspace: backend})
	if err != nil {
		return nil, err
	}
	return &TaskWorktrees{root: canonical, taskWriter: writer, toolDirs: toolDirs}, nil
}

type taskRecord struct {
	workspace.TaskTransition
	SourceID    string                       `json:"sourceId"`
	WorkspaceID string                       `json:"workspaceId"`
	ID          string                       `json:"-"`
	Source      string                       `json:"source"`
	CommonDir   string                       `json:"common"`
	Base        string                       `json:"base"`
	Setup       *workspace.TaskWorktreeSetup `json:"setup,omitzero"`
}

type taskCheckout struct {
	path   string
	record taskRecord
	git    taskGit
}

func taskRecordName(id string) string { return id + taskRecordSuffix }

func (w *TaskWorktrees) checkoutPath(id string) string { return filepath.Join(w.root, id) }

func (w *TaskWorktrees) CheckoutPath(id string) (string, error) {
	if !isTaskID(id) {
		return "", workspace.ErrTaskWorktreeNotFound
	}
	return w.checkoutPath(id), nil
}

func (w *TaskWorktrees) taskRepository(ctx context.Context, source session.Workspace) (string, error) {
	if err := directoryid.Verify(source); err != nil {
		return "", errors.Join(workspace.ErrTaskWorktreeChanged, err)
	}
	root, err := w.git.WorktreeRoot(ctx, source.Path())
	if err != nil || root == "" {
		return "", errors.Join(workspace.ErrVCSUnavailable, err)
	}
	if root != source.Path() {
		return "", workspace.ErrTaskWorktreeInput
	}
	if _, inside := filesystem.RelativeTo(root, w.root); inside {
		return "", fmt.Errorf("%w: task storage must be outside the source checkout", workspace.ErrTaskWorktreeInput)
	}
	return w.git.commonDirectory(ctx, root)
}

func newTaskID() (string, error) {
	var key [taskIDBytes]byte
	if _, err := rand.Read(key[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(key[:]), nil
}

func (w *TaskWorktrees) Classify(id, path string) (workspace.TaskState, error) {
	if filepath.Dir(path) != w.root || !isTaskID(filepath.Base(path)) {
		return 0, nil
	}
	task, err := w.openCheckout(filepath.Base(path))
	if errors.Is(err, workspace.ErrTaskWorktreeNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if task.record.WorkspaceID != id {
		return 0, nil
	}
	return task.record.State, nil
}

func (w *TaskWorktrees) List(ctx context.Context, filter workspace.TaskFilter) (workspace.TaskCatalog, error) {
	records, err := w.taskRecords(ctx)
	if err != nil {
		return workspace.TaskCatalog{}, err
	}
	catalog := workspace.TaskCatalog{SourceIDs: make(map[string]struct{})}
	for _, record := range records {
		if record.State != workspace.Released || record.ID == filter.TaskID || record.WorkspaceID == filter.WorkspaceID && filter.WorkspaceID != "" {
			catalog.SourceIDs[record.SourceID] = struct{}{}
		}
		if filter.TaskID != "" && record.ID != filter.TaskID ||
			filter.SourceID != "" && record.SourceID != filter.SourceID ||
			filter.WorkspaceID != "" && record.WorkspaceID != filter.WorkspaceID ||
			record.State == workspace.Released && filter.TaskID == "" && filter.WorkspaceID == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return workspace.TaskCatalog{}, err
		}
		task, err := w.checkout(record).Inspect(ctx)
		if err != nil {
			return workspace.TaskCatalog{}, err
		}
		catalog.Tasks = append(catalog.Tasks, task)
	}
	return catalog, nil
}

func (w *TaskWorktrees) taskRecords(ctx context.Context) ([]taskRecord, error) {
	root, err := os.OpenRoot(w.root)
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
		if errors.Is(err, workspace.ErrTaskWorktreeNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		records = append(records, task)
	}
	return records, nil
}

func (w *TaskWorktrees) OpenCheckout(id string) (workspace.TaskCheckout, error) {
	checkout, err := w.openCheckout(id)
	if err != nil {
		return nil, err
	}
	return checkout, nil
}

func (w *TaskWorktrees) openCheckout(id string) (*taskCheckout, error) {
	if !isTaskID(id) {
		return nil, workspace.ErrTaskWorktreeNotFound
	}
	root, err := os.OpenRoot(w.root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, workspace.ErrTaskWorktreeNotFound
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	record, err := readTaskRecord(root, id)
	if err != nil {
		return nil, err
	}
	return w.checkout(record), nil
}

func readTaskRecord(root *os.Root, id string) (taskRecord, error) {
	file, err := root.Open(taskRecordName(id))
	if errors.Is(err, os.ErrNotExist) {
		return taskRecord{}, workspace.ErrTaskWorktreeNotFound
	}
	if err != nil {
		return taskRecord{}, err
	}
	defer file.Close()
	record := taskRecord{ID: id}
	if err := json.UnmarshalRead(file, &record, json.RejectUnknownMembers(true)); err != nil {
		return taskRecord{}, fmt.Errorf("workspace: decode task worktree record: %w", err)
	}
	missing := record.SourceID == "" || record.Version == "" || record.At.IsZero() || !validTaskSHA(record.Base)
	relative := !filepath.IsAbs(record.Source) || !filepath.IsAbs(record.CommonDir)
	unknownState := record.State < workspace.Preparing || record.State > workspace.Released
	if missing || relative || unknownState || record.State == workspace.Preparing && record.Setup == nil {
		return taskRecord{}, errors.New("workspace: invalid task worktree record")
	}
	return record, nil
}

func (w *TaskWorktrees) checkout(record taskRecord) *taskCheckout {
	return &taskCheckout{path: w.checkoutPath(record.ID), record: record, git: w.git}
}

func (t *taskCheckout) SourcePath() string { return t.record.Source }

func (t *taskCheckout) RequireReady(version string) error {
	switch t.record.State {
	case workspace.Ready:
		if version != t.record.Version {
			return workspace.ErrTaskVersionConflict
		}
		return nil
	case workspace.Released:
		return workspace.ErrTaskWorktreeNotFound
	default:
		return workspace.ErrTaskNotReady
	}
}

func (t *taskCheckout) Inspect(ctx context.Context) (workspace.TaskWorktree, error) {
	if t.record.State != workspace.Ready {
		return t.record.view(false), nil
	}
	registration, err := t.checkoutRegistration(ctx)
	if err != nil {
		return workspace.TaskWorktree{}, err
	}
	return t.record.view(registration != nil), nil
}

func (r taskRecord) view(available bool) workspace.TaskWorktree {
	return workspace.TaskWorktree{
		TaskTransition: r.TaskTransition, SourceID: r.SourceID, WorkspaceID: r.WorkspaceID, ID: r.ID, Base: r.Base,
		Setup: r.Setup, Available: available,
	}
}

type taskGit struct{ git.Workspace }

func (g taskGit) commonDirectory(ctx context.Context, path string) (string, error) {
	common, err := g.value(ctx, path, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	return filesystem.CanonicalDirectory(common)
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

// The plan fixes every version its write passes through, so the record alone
// tells a successor how far the write got.
type taskChange struct {
	Manifest string                   `json:"manifest"`
	From     workspace.TaskTransition `json:"from"`
	Started  workspace.TaskTransition `json:"started"`
	Done     workspace.TaskTransition `json:"done"`
}

func (t *taskCheckout) change(started, done workspace.TaskState) taskChange {
	return taskChange{Manifest: t.path + taskRecordSuffix, From: t.record.TaskTransition, Started: workspace.Transition(started), Done: workspace.Transition(done)}
}

type taskProgress struct {
	root   *os.Root
	record taskRecord
}

func (p *taskProgress) at(step workspace.TaskTransition) bool {
	return p.record.Version == step.Version
}

func (p *taskProgress) advance(step workspace.TaskTransition) error {
	if p.at(step) {
		return nil
	}
	p.record.TaskTransition = step
	if err := writeTaskRecord(p.root, p.record); err != nil {
		return errors.Join(operation.ErrOutcomePending, err)
	}
	return nil
}

// A write marks the record as started right before it touches a checkout. Its
// refusal leaves both checkouts and the reviewed version as they were.
func (c taskChange) commit(host taskWriteHost, write func(*taskProgress) error) ([]byte, error) {
	root, err := os.OpenRoot(filepath.Dir(c.Manifest))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	record, err := readTaskRecord(root, strings.TrimSuffix(filepath.Base(c.Manifest), taskRecordSuffix))
	if err != nil {
		return nil, err
	}
	progress := &taskProgress{root: root, record: record}
	if !progress.at(c.Done) {
		if !progress.at(c.From) && !progress.at(c.Started) {
			return nil, workspace.ErrTaskWorktreeChanged
		}
		if err := write(progress); err != nil {
			if errors.Is(err, operation.ErrOutcomePending) {
				return nil, err
			}
			return nil, errors.Join(err, progress.advance(c.From))
		}
		if err := progress.advance(c.Done); err != nil {
			return nil, err
		}
	}
	return host.receipt(progress.record.view(c.Done.State == workspace.Ready))
}

func writeTaskRecord(root *os.Root, record taskRecord) error {
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	return publishTaskFile(root, taskRecordName(record.ID), raw)
}

// Each file has one writer at a time, so a pending one that is already there was
// left by a writer that was killed.
func publishTaskFile(root *os.Root, name string, raw []byte) error {
	pending := name + taskPendingSuffix
	file, err := root.OpenFile(pending, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, filesystem.PrivateFileMode)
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
	return syncTaskDirectory(root)
}

func syncTaskDirectory(root *os.Root) error {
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
