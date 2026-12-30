package protocol

import (
	"cmp"
	"slices"
	"strings"
)

func compareDecimal(left, right string) int {
	return cmp.Or(cmp.Compare(len(left), len(right)), strings.Compare(left, right))
}

// CompareItems orders the items of a history from the oldest to the newest.
func CompareItems(a, b Item) int { return compareDecimal(a.Ordinal, b.Ordinal) }

// Apply returns the next view without modifying the current one.
func (v SessionView) Apply(change ViewChange) (SessionView, error) {
	key := v.Info.Key()
	if change.Info.Key() != key || slices.ContainsFunc(change.Items, func(item Item) bool { return item.SessionKey != key }) {
		return SessionView{}, ErrInvalidResponse
	}
	revised := ItemPage{Page: Page[Item]{Data: change.Items}, Runs: change.Runs, Inputs: change.Inputs}
	return SessionView{Info: change.Info, Items: v.Items.join(revised), Requests: change.Requests}, nil
}

// Extend adds the preceding page of history in newest-first order.
func (v SessionView) Extend(earlier ItemPage) SessionView {
	v.Items = earlier.join(v.Items)
	return v
}

// Pages and watch changes carry the same stable ordering. A revision
// occupies its original position. The older page keeps the cursor.
func (p ItemPage) join(later ItemPage) ItemPage {
	p.Data = mergeRevisions(p.Data, later.Data, func(a, b Item) int { return CompareItems(b, a) })
	p.Runs = mergeRevisions(p.Runs, later.Runs, func(a, b Run) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), strings.Compare(a.ID, b.ID))
	})
	p.Inputs = mergeRevisions(unappliedInputs(p.Inputs, later.Data), later.Inputs, func(a, b InputRecord) int {
		return compareDecimal(a.Delivery.Sequence, b.Delivery.Sequence)
	})
	return p
}

// Once a message enters history, its item represents the accepted input.
// Inputs on the later page are already absent from that page's history.
func unappliedInputs(inputs []InputRecord, added []Item) []InputRecord {
	if len(inputs) == 0 || len(added) == 0 {
		return inputs
	}
	entered := make(map[string]bool)
	for i := range added {
		if added[i].Kind == ItemUser {
			entered[added[i].ID] = true
		}
	}
	if len(entered) == 0 {
		return inputs
	}
	return slices.DeleteFunc(slices.Clone(inputs), func(input InputRecord) bool {
		return entered[input.Delivery.UserItemID]
	})
}

// At the same position, consume both records and keep the later one.
func mergeRevisions[T any](older, later []T, compare func(T, T) int) []T {
	if len(later) == 0 {
		return older
	}
	if len(older) == 0 {
		return later
	}
	out := make([]T, 0, len(older)+len(later))
	for len(older) > 0 && len(later) > 0 {
		order := compare(older[0], later[0])
		if order < 0 {
			out = append(out, older[0])
			older = older[1:]
			continue
		}
		if order == 0 {
			older = older[1:]
		}
		out = append(out, later[0])
		later = later[1:]
	}
	return append(append(out, older...), later...)
}
