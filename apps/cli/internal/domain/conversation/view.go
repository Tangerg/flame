package conversation

import (
	"cmp"
	"maps"
	"reflect"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Blocks indexes the resolved items of an immutable view. A later page
// shares the display data of every item it did not revise.
type Blocks map[string]*Block

func (b Blocks) With(later Blocks) Blocks {
	if len(later) == 0 {
		return b
	}
	if len(b) == 0 {
		return later
	}
	merged := make(Blocks, len(b)+len(later))
	maps.Copy(merged, b)
	maps.Copy(merged, later)
	return merged
}

// View shares one Runtime view with all its readers. The binding resolves the
// workspace, message content and review forms before publishing it. Readers
// treat the view and its contents as immutable.
type View struct {
	protocol.SessionView
	Workspace  workspace.Binding
	Blocks     Blocks
	Interrupts []Interrupt
}

// HistoryPage carries resolved content across the asynchronous page read.
// Only the SDK determines which Items are present and in what order.
type HistoryPage struct {
	Items  protocol.ItemPage
	Blocks Blocks
}

// WithEarlier keeps revisions received while the pages were in flight.
func (v View) WithEarlier(earlier ...HistoryPage) View {
	if len(earlier) == 0 {
		return v
	}
	pages := make([]protocol.ItemPage, len(earlier))
	for i, p := range earlier {
		pages[i] = p.Items
	}
	v.SessionView = v.SessionView.Extend(pages...)
	blocks := make(Blocks, len(v.Items.Data))
	for _, p := range slices.Backward(earlier) {
		maps.Copy(blocks, p.Blocks)
	}
	maps.Copy(blocks, v.Blocks)
	v.Blocks = blocks
	return v
}

// WithLoadedHistory keeps earlier pages across a new watch of the same
// history. The latest page must reach a settled turn from the old view.
// An open tool or an unresolved effect can appear outside that page and
// cannot prove that the intervening items and revisions are present.
func (v View) WithLoadedHistory(previous View) View {
	if v.Items.NextCursor == "" || previous.Info.LastRoot == nil || len(previous.Info.Current.Unresolved) > 0 {
		return v
	}
	for _, item := range v.Items.Data {
		if _, loaded := previous.Blocks[item.ID]; loaded && item.RunID == previous.Info.LastRootID() {
			return v.WithEarlier(HistoryPage{Items: previous.Items, Blocks: previous.Blocks})
		}
	}
	return v
}

func (v View) Transcript() []Block {
	blocks := make([]Block, 0, len(v.Items.Data))
	for _, item := range slices.Backward(v.Items.Data) {
		blocks = append(blocks, *v.Blocks[item.ID])
	}
	return blocks
}

func (v View) Session() Session {
	session := SessionOf(v.Info)
	session.Workspace = v.Workspace
	return session
}

// SamePage compares the loaded history and pending requests independently
// of catalog edits such as a change to the session title.
func (v View) SamePage(other View) bool {
	return reflect.DeepEqual(v.Items, other.Items) && reflect.DeepEqual(v.Requests, other.Requests)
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
	return v.RunByID(cmp.Or(v.Info.ActiveRootID, v.Info.LastRootID()))
}

func (v View) ActiveRun() (protocol.Run, bool) {
	return v.RunByID(v.Info.ActiveRootID)
}

// A command follows one admitted root. Only the latest root can show the
// Session's current plan, and only its active root can accept answers.
type RunView struct {
	Root       *protocol.Run
	Runs       []*protocol.Run
	Transcript []Block
	Plan       *protocol.Plan
	Interrupts []Interrupt
}

type RunUpdate struct {
	Snapshot   *RunView
	Preview    *protocol.PreviewDelta
	PreviewEnd *protocol.PreviewEnd
}

func (v View) ForRun(id string) *RunView {
	result := &RunView{Transcript: make([]Block, 0, len(v.Items.Data))}
	members := make(map[string]bool)
	for i := range v.Items.Runs {
		run := &v.Items.Runs[i]
		if run.RootRunID != id {
			continue
		}
		result.Runs = append(result.Runs, run)
		members[run.ID] = true
		if run.ID == id {
			result.Root = run
		}
	}
	if result.Root == nil {
		return nil
	}

	for _, item := range slices.Backward(v.Items.Data) {
		if members[item.RunID] {
			result.Transcript = append(result.Transcript, *v.Blocks[item.ID])
		}
	}
	if v.Info.ActiveRootID == id {
		result.Interrupts = v.Interrupts
	}
	if latest, ok := v.LatestRun(); ok && latest.ID == id {
		result.Plan = v.Info.Current.Plan
	}
	return result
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
