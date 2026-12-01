package execution

import (
	"context"
	"strconv"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	scoperun "github.com/Tangerg/scope/agent/run"
)

type executionLogCache struct {
	mu     sync.Mutex
	commit string
	log    scoperun.Log
	view   *scoperun.TreeInspection
}

func (c *executionLogCache) decode(ctx context.Context, store runs.ExecutionTreeStore, head runs.ExecutionTreeHead, root scoperun.ProcessID) (scoperun.Log, error) {
	c.mu.Lock()
	if c.commit == head.CommitID && c.log.Root == root && uint64(c.log.Head()) == head.Sequence && strconv.FormatUint(uint64(c.log.Epoch()), 10) == head.Writer {
		history := c.log
		c.mu.Unlock()
		return history, nil
	}
	c.mu.Unlock()
	history, err := readExecutionTree(ctx, store, head, root)
	if err == nil {
		c.remember(head, history)
	}
	return history, err
}

func (c *executionLogCache) remember(head runs.ExecutionTreeHead, history scoperun.Log) {
	c.mu.Lock()
	c.commit, c.log, c.view = head.CommitID, history, nil
	c.mu.Unlock()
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
	defer c.mu.Unlock()
	current := c.log.Root == history.Root && c.log.Head() == history.Head() && c.log.Epoch() == history.Epoch()
	if current && c.view != nil {
		return *c.view, nil
	}
	view, err := history.Inspect()
	if err == nil && current {
		c.view = &view
	}
	return view, err
}
