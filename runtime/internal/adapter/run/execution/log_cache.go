package execution

import (
	"context"
	"strconv"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	scoperun "github.com/Tangerg/scope/agent/run"
)

// executionLogCache holds the live tree's log with its Fold, so a read after an
// append replays only the appended entries. commit is empty while an appended
// log awaits its commit, so decode never returns uncommitted entries.
type executionLogCache struct {
	mu     sync.Mutex
	commit string
	log    scoperun.Log
	fold   scoperun.Fold
}

func (c *executionLogCache) decode(ctx context.Context, store runs.ExecutionTreeStore, head runs.ExecutionTreeHead, root scoperun.ProcessID) (scoperun.Log, error) {
	c.mu.Lock()
	if c.commit == head.CommitID && c.log.Root == root && uint64(c.log.Head()) == head.Sequence && strconv.FormatUint(uint64(c.log.Epoch()), 10) == head.Writer {
		history := c.log
		c.mu.Unlock()
		return history, nil
	}
	c.mu.Unlock()
	history, err := readExecutionEntries(ctx, store, head, root)
	if err != nil {
		return scoperun.Log{}, err
	}
	return history, c.hold(head.CommitID, history)
}

// stage folds an appended log before it is committed, so an invalid batch is
// refused before it is persisted.
func (c *executionLogCache) stage(history scoperun.Log) error {
	return c.hold("", history)
}

func (c *executionLogCache) committed(head runs.ExecutionTreeHead, history scoperun.Log) error {
	return c.hold(head.CommitID, history)
}

func (c *executionLogCache) forget() {
	c.mu.Lock()
	c.commit, c.log, c.fold = "", scoperun.Log{}, scoperun.Fold{}
	c.mu.Unlock()
}

func (c *executionLogCache) hold(commit string, history scoperun.Log) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.extendedBy(history) {
		c.fold = scoperun.Fold{}
	}
	if err := c.fold.Advance(history, nil); err != nil {
		c.commit, c.log = "", scoperun.Log{}
		return err
	}
	c.commit, c.log = commit, history
	return nil
}

// A log extends the cached one when it still holds the cached head from the
// same writer, so Scope folds only the entries after it.
func (c *executionLogCache) extendedBy(history scoperun.Log) bool {
	head := c.log.Head()
	if head == 0 || history.Root != c.log.Root || history.Head() < head {
		return false
	}
	first := history.Entries[0].LSN
	return first <= head && history.Entries[head-first].Epoch == c.log.Epoch()
}

func (i *interactionSession) inspectCommittedTree(ctx context.Context) (scoperun.TreeInspection, error) {
	history, err := i.committedTree(ctx, i.rootID)
	if err != nil {
		return scoperun.TreeInspection{}, err
	}
	return i.logCache.inspect(history)
}

func (c *executionLogCache) inspect(history scoperun.Log) (scoperun.TreeInspection, error) {
	c.mu.Lock()
	if c.log.Head() != 0 && c.log.Root == history.Root && c.log.Head() == history.Head() && c.log.Epoch() == history.Epoch() {
		defer c.mu.Unlock()
		return c.fold.Inspect()
	}
	c.mu.Unlock()
	return history.Inspect()
}
