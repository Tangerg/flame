package terminal

import (
	"context"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/oolong/ui/core/program"
)

const draftPersistenceDelay = 150 * time.Millisecond

// The editor owns the latest edit. Only the snapshot being written leaves
// the UI goroutine, even when more edits arrive during a slow write.
type draftAutosave struct {
	stopDelay func()
	writing   *program.Task
	due       bool
}

func (d *draftAutosave) cancelPending() {
	if d.stopDelay != nil {
		d.stopDelay()
		d.stopDelay = nil
	}
	d.due = false
}

func (c *promptComposer) scheduleDraftPersistence() {
	d := &c.drafts
	d.cancelPending()
	d.stopDelay = c.after(draftPersistenceDelay, func() {
		d.stopDelay = nil
		d.due = true
		c.autosave()
	})
}

func (c *promptComposer) autosave() {
	d := &c.drafts
	if d.writing != nil || !d.due {
		return
	}
	d.due = false
	draft, err := c.unsentDraft()
	if err != nil {
		c.report(workbenchDraft, err)
		return
	}
	store, id := c.workbench, c.session.Info.ID
	var task *program.Task
	task, err = c.scope.Start(program.Work[struct{}]{
		Run: func(ctx context.Context) (struct{}, error) {
			if err := ctx.Err(); err != nil {
				return struct{}{}, err
			}
			return struct{}{}, store.SaveDraft(id, draft)
		},
		Apply: func(_ struct{}, err error) {
			if d.writing != task {
				return
			}
			d.writing = nil
			c.report(workbenchDraft, err)
			c.autosave()
		},
		Discard: discardTaskResult[struct{}],
	})
	if err != nil {
		c.report(workbenchDraft, err)
		return
	}
	d.writing = task
}

// A draft-consuming change must follow the in-flight write. Done closes
// before UI delivery, so joining the write here never waits on this frame.
func (c *promptComposer) commitAuthoring(apply func() error) error {
	d := &c.drafts
	if d.writing != nil {
		<-d.writing.Done()
		d.writing = nil
	}
	if err := apply(); err != nil {
		c.autosave()
		return err
	}
	d.cancelPending()
	return nil
}

func (c *promptComposer) saveCurrentDraft() (workbench.Draft, error) {
	draft, err := c.unsentDraft()
	if err != nil {
		c.report(workbenchDraft, err)
		return workbench.Draft{}, err
	}
	return draft, c.saveDraft(draft)
}

func (c *promptComposer) saveDraft(draft workbench.Draft) error {
	err := c.commitAuthoring(func() error {
		return c.workbench.SaveDraft(c.session.Info.ID, draft)
	})
	c.report(workbenchDraft, err)
	return err
}
