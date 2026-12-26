package protocol

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

func compareDecimal(left, right string) int {
	return cmp.Or(cmp.Compare(len(left), len(right)), strings.Compare(left, right))
}

// CompareItems orders the items of a history from the oldest to the newest.
func CompareItems(a, b Item) int { return compareDecimal(a.Ordinal, b.Ordinal) }

// Apply returns the view that the change leads to.
func (view SessionView) Apply(change ViewChange) (SessionView, error) {
	key := view.Info.Key()
	if change.Info.Key() != key || slices.ContainsFunc(change.Items, func(item Item) bool { return item.SessionKey != key }) {
		return SessionView{}, ErrInvalidResponse
	}
	revised := ItemPage{Page: Page[Item]{Data: change.Items}, Runs: change.Runs, Inputs: change.Inputs}
	return SessionView{Info: change.Info, Items: view.Items.join(revised), Requests: change.Requests}, nil
}

// Extend returns the view with the page of history before it.
func (view SessionView) Extend(earlier ItemPage) SessionView {
	view.Items = earlier.join(view.Items)
	return view
}

// join adds what was read later. The later page wins, and the earlier one still
// says where the history goes on.
func (page ItemPage) join(later ItemPage) ItemPage {
	items := index(func(item Item) string { return item.ID }, page.Data, later.Data)
	inputs := index(func(input InputRecord) string { return input.Delivery.UserItemID }, page.Inputs, later.Inputs)
	// A message that has entered the history is no input any more.
	maps.DeleteFunc(inputs, func(id string, _ InputRecord) bool { _, entered := items[id]; return entered })
	runs := index(func(run Run) string { return run.ID }, page.Runs, later.Runs)
	return ItemPage{
		Page: Page[Item]{PageContinuation: page.PageContinuation, Data: slices.SortedFunc(maps.Values(items), func(a, b Item) int { return CompareItems(b, a) })},
		Runs: slices.SortedFunc(maps.Values(runs), func(a, b Run) int {
			return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), strings.Compare(a.ID, b.ID))
		}),
		Inputs: slices.SortedFunc(maps.Values(inputs), func(a, b InputRecord) int {
			return compareDecimal(a.Delivery.Sequence, b.Delivery.Sequence)
		}),
	}
}

func index[T any](key func(T) string, lists ...[]T) map[string]T {
	records := map[string]T{}
	for _, list := range lists {
		for _, record := range list {
			records[key(record)] = record
		}
	}
	return records
}
