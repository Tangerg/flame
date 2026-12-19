package runs

import (
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

// One execution fact may emit several events. All of them describe a
// single write, or none at all for transient output.
type reduction struct {
	events     []ProjectionEvent
	commit     *EventCommit
	fileChange *workspace.FileChangeNotice
}

func (r *reducer) durable() reduction {
	return reduction{commit: r.newEventCommit()}
}

func (r *reducer) newEventCommit() *EventCommit {
	return &EventCommit{
		RunID: r.cfg.Opened.ID(), SessionID: r.cfg.Opened.SessionID(), SegmentID: r.cfg.Opened.ActiveSegmentID(),
	}
}

func (p *reduction) completeItem(write ItemWrite) {
	p.commit.Items = append(p.commit.Items, write)
	p.events = append(p.events, ItemCompleted{Item: write.Item()})
}

func (r *reducer) settleItem(p *reduction, settlement transcript.Replacement, paths []string) {
	p.completeItem(ItemWrite{settlement: &settlement})
	// Isolated tools mutate their scratch checkout. Only shared workspace changes
	// need a file invalidation after the commit.
	if len(paths) > 0 && !r.cfg.Isolated {
		p.fileChange = &workspace.FileChangeNotice{CWD: r.cfg.WorkspaceCWD, Paths: slices.Clone(paths)}
	}
}

func (r *reducer) finishSegment(p *reduction, terminal SegmentFinished) {
	// Late subscribers need the final Plan before segment.finished.
	if r.plan != nil {
		p.events = append(p.events, r.plan.clone())
		r.plan = nil
	}
	p.commit.Run = &terminal.Run
	p.events = append(p.events, terminal)
}
