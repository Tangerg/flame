package runs

import (
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

// One execution fact may emit several events. All of them describe a
// single write, or none at all for transient output.
type reduction struct {
	preview    *previewText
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

func (r *reduction) completeItem(write ItemWrite) {
	r.commit.Items = append(r.commit.Items, write)
}

func (r *reducer) settleItem(p *reduction, settlement transcript.Replacement, paths []string) {
	p.completeItem(ItemWrite{settlement: &settlement})
	// Isolated tools mutate their scratch checkout. Only shared workspace changes
	// need a file invalidation after the commit.
	if len(paths) > 0 && !r.cfg.Isolated {
		p.fileChange = &workspace.FileChangeNotice{CWD: r.cfg.Workspace.Path(), Paths: slices.Clone(paths)}
	}
}
