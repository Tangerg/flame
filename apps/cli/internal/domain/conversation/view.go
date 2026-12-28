package conversation

import (
	"cmp"
	"maps"
	"reflect"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// View shares one Runtime view with all its readers. The binding resolves the
// workspace, message content and review forms before publishing it. Readers
// treat the view and its contents as immutable.
type View struct {
	protocol.SessionView
	Workspace  workspace.Binding
	Blocks     map[string]Block
	Interrupts []Interrupt
}

// HistoryPage carries resolved content across the asynchronous page read.
// Only the SDK determines which Items are present and in what order.
type HistoryPage struct {
	Items  protocol.ItemPage
	Blocks map[string]Block
}

// WithEarlier keeps revisions received while the page was in flight.
func (v View) WithEarlier(earlier HistoryPage) View {
	v.SessionView = v.SessionView.Extend(earlier.Items)
	blocks := make(map[string]Block, len(v.Items.Data))
	maps.Copy(blocks, earlier.Blocks)
	maps.Copy(blocks, v.Blocks)
	v.Blocks = blocks
	return v
}

// WithLoadedHistory keeps earlier pages across a new watch of the same
// history. The latest page must reach a settled turn from the old view.
// An open tool or an unresolved effect can appear outside that page and
// cannot prove that the intervening items and revisions are present.
func (v View) WithLoadedHistory(previous View) View {
	if v.Items.NextCursor == "" || previous.Info.LastRootID == "" || len(previous.Info.Current.Unresolved) > 0 {
		return v
	}
	for _, item := range v.Items.Data {
		if _, loaded := previous.Blocks[item.ID]; loaded && item.RunID == previous.Info.LastRootID {
			return v.WithEarlier(HistoryPage{Items: previous.Items, Blocks: previous.Blocks})
		}
	}
	return v
}

func (v View) Transcript() []Block {
	blocks := make([]Block, 0, len(v.Items.Data))
	for _, item := range slices.Backward(v.Items.Data) {
		blocks = append(blocks, v.Blocks[item.ID])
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
	return v.Items.PageContinuation == other.Items.PageContinuation &&
		sameRecords(v.Items.Data, other.Items.Data) &&
		sameRecords(v.Items.Runs, other.Items.Runs) &&
		sameRecords(v.Items.Inputs, other.Items.Inputs) &&
		sameRecords(v.Requests, other.Requests)
}

// A watch change may leave an empty collection nil. A snapshot uses an empty array.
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
