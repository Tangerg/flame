package sessions

import (
	"errors"
	"strconv"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/packages/go-sdk/pagination"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

var ErrItemExceedsWindow = errors.New("sessions: an item exceeds the requested byte budget")

type ItemWindow struct {
	items   int
	bytes   int
	measure func(transcript.Item) (int, error)
}

func NewItemWindow(count, size pagination.RequestedLimit, maximumBytes int, measure func(transcript.Item) (int, error)) (ItemWindow, error) {
	items, err := count.Resolve(itemPageLimit)
	if err != nil {
		return ItemWindow{}, err
	}
	bytes, err := size.Resolve(maximumBytes)
	if err != nil {
		return ItemWindow{}, err
	}
	return ItemWindow{items: items, bytes: bytes, measure: measure}, nil
}

type ItemWalker func(limit int, visit transcript.ItemVisitor) error

func (w ItemWindow) ReadSessionTail(sessionID identity.SessionID, walk ItemWalker) (ItemPage, error) {
	return w.read(Items(sessionID), transcript.NewestFirst, true, walk)
}

func (w ItemWindow) read(scope ItemScope, order transcript.SequenceOrder, allowEmpty bool, walk ItemWalker) (ItemPage, error) {
	var page ItemPage
	var last, omitted int64
	remaining := w.bytes
	err := walk(w.items+1, func(entry transcript.SequencedItem) (bool, error) {
		if len(page.Items) == w.items {
			omitted = entry.Sequence
			return false, nil
		}
		size, err := w.measure(entry.Item)
		if err != nil {
			return false, err
		}
		if len(page.Items) != 0 {
			size++
		}
		if size > remaining {
			omitted = entry.Sequence
			return false, nil
		}
		remaining -= size
		last = entry.Sequence
		page.Items = append(page.Items, entry.Item)
		return true, nil
	})
	if err != nil {
		return ItemPage{}, err
	}
	if omitted == 0 {
		return page, nil
	}
	if last == 0 {
		if !allowEmpty {
			return ItemPage{}, ErrItemExceedsWindow
		}
		// A snapshot can retain the Session and its cursor even if its latest Item is too large.
		last = omitted + 1
	}
	filters, err := scope.cursorFilters(order)
	if err != nil {
		return ItemPage{}, err
	}
	page.NextCursor, err = pagination.Encode(itemPageNamespace, filters, []string{strconv.FormatInt(last, 10)})
	return page, err
}
