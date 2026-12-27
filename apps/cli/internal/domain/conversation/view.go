package conversation

import (
	"cmp"
	"reflect"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// View shares one Runtime view with all its readers. The binding resolves the
// workspace, message content and review forms before publishing it. Readers
// treat the view and its slices as immutable.
type View struct {
	protocol.SessionView
	Workspace  workspace.Workspace
	Transcript []Block
	Interrupts []Interrupt
}

func (v View) Session() Session {
	return Session{SessionInfo: v.Info, Workspace: v.Workspace}
}

func (s Session) EmptyView() View {
	return View{SessionView: protocol.SessionView{Info: s.SessionInfo}, Workspace: s.Workspace}
}

// SameContent leaves catalog edits such as a title change out of the
// decision to replace the current conversation.
func (v View) SameContent(other View) bool {
	return v.Info.Key() == other.Info.Key() && v.Workspace == other.Workspace &&
		v.Items.PageContinuation == other.Items.PageContinuation &&
		sameRecords(v.Items.Data, other.Items.Data) &&
		sameRecords(v.Items.Runs, other.Items.Runs) &&
		sameRecords(v.Items.Inputs, other.Items.Inputs) &&
		sameRecords(v.Requests, other.Requests)
}

// EmptyView and incremental updates can leave a collection nil where
// a full snapshot carries an empty array.
func sameRecords[T any](a, b []T) bool {
	return len(a) == 0 && len(b) == 0 || reflect.DeepEqual(a, b)
}

func (v View) RunByID(id string) (protocol.Run, bool) {
	for _, run := range v.Items.Runs {
		if run.ID == id {
			return run, true
		}
	}
	return protocol.Run{}, false
}

func (v View) Roots() map[string]string {
	roots := make(map[string]string, len(v.Items.Runs))
	for _, run := range v.Items.Runs {
		roots[run.ID] = run.RootRunID
	}
	return roots
}

func (v View) LatestRun() (protocol.Run, bool) {
	return v.RunByID(cmp.Or(v.Info.ActiveRootID, v.Info.LastRootID))
}

func (v View) ActiveRun() (protocol.Run, bool) {
	return v.RunByID(v.Info.ActiveRootID)
}

func (v View) HasWhole(run protocol.Run) bool {
	return v.Items.NextCursor == "" || slices.ContainsFunc(v.Items.Data, func(item protocol.Item) bool { return item.ID == run.OpeningItemID })
}

func (v View) Delivery(id string) (protocol.Delivery, bool) {
	for _, input := range v.Items.Inputs {
		if input.Delivery.UserItemID == id {
			return input.Delivery, true
		}
	}
	for _, item := range v.Items.Data {
		if item.ID == id && item.Body.Delivery != nil {
			return *item.Body.Delivery, true
		}
	}
	return protocol.Delivery{}, false
}

func (v View) RunningDescendants() int {
	count := 0
	for _, run := range v.Items.Runs {
		if run.ParentRunID != "" && run.RootRunID == v.Info.ActiveRootID && run.Status == protocol.RunStatusRunning {
			count++
		}
	}
	return count
}
