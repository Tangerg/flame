package protocol

import (
	"slices"
	"strings"
)

func compareDecimal(left, right string) int {
	if len(left) != len(right) {
		return len(left) - len(right)
	}
	return strings.Compare(left, right)
}

// Apply constructs a complete, bounded page before advancing the cursor.
// Detail caches still have to honor the invalidated sections.
func (view SessionView) Apply(change ViewChange) (SessionView, error) {
	fail := func() (SessionView, error) { return SessionView{}, ErrInvalidResponse }
	if view.Cursor == "" || change.Previous != view.Cursor || change.Cursor == "" || change.Cursor == view.Cursor {
		return fail()
	}
	if change.Info != nil {
		if change.Info.ID != view.Info.ID || change.Info.HistoryID != view.Info.HistoryID {
			return fail()
		}
		view.Info = *change.Info
	}
	if change.Inputs != nil {
		view.Inputs = *change.Inputs
	} else if slices.Contains(change.Invalidate, ViewInputs) {
		return fail()
	}
	if change.Requests != nil {
		view.Requests = *change.Requests
	} else if slices.Contains(change.Invalidate, ViewRequests) {
		return fail()
	}
	byID := make(map[string]Item, len(view.Items.Data))
	if !slices.Contains(change.Invalidate, ViewHistory) {
		for _, item := range view.Items.Data {
			byID[item.ID] = item
		}
	}
	changed := map[string]bool{}
	for _, id := range change.InvalidItems {
		if _, ok := byID[id]; !ok {
			return fail()
		}
		delete(byID, id)
		changed[id] = true
	}
	for _, item := range change.Items {
		if changed[item.ID] || item.SessionID != view.Info.ID || item.HistoryID != view.Info.HistoryID {
			return fail()
		}
		if old, ok := byID[item.ID]; ok && (old.Ordinal != item.Ordinal || compareDecimal(old.Revision, item.Revision) > 0) {
			return fail()
		}
		changed[item.ID] = true
		byID[item.ID] = item
	}
	items := make([]Item, 0, len(byID))
	for _, item := range byID {
		items = append(items, item)
	}
	slices.SortFunc(items, func(a, b Item) int { return compareDecimal(b.Ordinal, a.Ordinal) })
	for i := 1; i < len(items); i++ {
		if items[i].Ordinal == items[i-1].Ordinal {
			return fail()
		}
	}
	view.Items = Page[Item]{Data: items, PageContinuation: change.PageContinuation}
	view.Cursor = change.Cursor
	return view, nil
}
