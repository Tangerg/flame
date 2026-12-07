package protocol

import flameidentity "github.com/Tangerg/flame/sdk/go/identity"

const MaximumPaginationCursorCharacters = flameidentity.MaximumCursorCharacters

type PageQuery struct {
	Limit  *int   `json:"limit,omitzero"`
	Cursor string `json:"cursor,omitempty"`
}

type List[T any] struct {
	Data []T `json:"data"`
}

func NewList[T any](data []T) *List[T] {
	return &List[T]{Data: listRows(data)}
}

// Go reflection cannot name an uninstantiated generic type, so the continuation
// constraint lives on this embedded type rather than on each Page instantiation.
type PageContinuation struct {
	NextCursor string `json:"nextCursor,omitempty"`
}

type Page[T any] struct {
	Data []T `json:"data"`
	PageContinuation
}

func NewPageWithCursor[T any](data []T, nextCursor string) *Page[T] {
	return &Page[T]{
		Data:             listRows(data),
		PageContinuation: PageContinuation{NextCursor: nextCursor},
	}
}

// An empty result is an array in every JSON encoder used by clients.
func listRows[T any](data []T) []T {
	if data == nil {
		return []T{}
	}
	return data
}
