package terminal

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/Tangerg/oolong/ui/base"
)

type readingSearchResult struct {
	base.Result
	Err     error
	request *readingSearchRequest
}

type readingSearchRequest struct {
	layout  base.TranscriptLayout
	query   string
	context context.Context
	cancel  context.CancelFunc
}

type readingSearch struct {
	query    string
	changed  chan struct{}
	mu       sync.Mutex
	requests chan *readingSearchRequest
	results  chan readingSearchResult
	stop     chan struct{}
	done     chan struct{}
	current  *readingSearchRequest
	once     sync.Once
}

func newReadingSearch() *readingSearch {
	search := &readingSearch{changed: make(chan struct{}, 1), requests: make(chan *readingSearchRequest, 1), results: make(chan readingSearchResult, 1), stop: make(chan struct{}), done: make(chan struct{})}
	go search.run()
	return search
}

func (s *readingSearch) Find(content *base.Transcript, query string) {
	s.query = strings.TrimSpace(query)
	s.mu.Lock()
	if s.current != nil {
		s.current.cancel()
		s.current = nil
	}
	s.mu.Unlock()
	if err := content.SetMatches(content.Layout(), nil); err != nil && !errors.Is(err, base.ErrStaleMatches) {
		panic(err)
	}
	select {
	case s.changed <- struct{}{}:
	default:
	}
}

func (s *readingSearch) submit(layout base.TranscriptLayout) {
	if layout.Width() == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.stop:
		return
	default:
	}
	if s.current != nil {
		if s.current.layout.SameProjection(layout) && s.current.query == s.query {
			return
		}
		s.current.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	request := &readingSearchRequest{layout: layout, query: s.query, context: ctx, cancel: cancel}
	s.current = request
	select {
	case <-s.requests:
	default:
	}
	select {
	case <-s.results:
	default:
	}
	select {
	case s.requests <- request:
	case <-s.stop:
		cancel()
	}
}

func (s *readingSearch) Current(result readingSearchResult) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return result.request != nil && s.current == result.request && result.request.context.Err() == nil
}

// Subscribe and capture the committed layout on the UI owner. Dispatching an
// observation does not invalidate the frame it just observed.
func (s *readingSearch) listen(ctx context.Context, tasks taskRunner, lease operationLease, content func() *base.Transcript, accept func(readingSearchResult)) {
	for {
		var changes <-chan struct{}
		if err := tasks.dispatch.Dispatch(ctx, func() error {
			if !tasks.operations.Current(lease) {
				return context.Canceled
			}
			if s.query != "" {
				changes = tasks.scene.Changes()
				s.submit(content().Layout())
			}
			return nil
		}); err != nil {
			return
		}
		select {
		case <-changes:
		case <-s.changed:
		case result, ok := <-s.results:
			if !ok {
				return
			}
			if err := tasks.dispatch.Invoke(ctx, func() error {
				if tasks.operations.Current(lease) && s.Current(result) {
					accept(result)
				}
				return nil
			}); err != nil {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func (s *readingSearch) accept(content *base.Transcript, result readingSearchResult) (bool, error) {
	if result.Err != nil {
		return true, result.Err
	}
	err := content.SetMatches(result.request.layout, result.Matches)
	if errors.Is(err, base.ErrStaleMatches) {
		return false, nil
	}
	return true, err
}

func stepReadingMatch(content *base.Transcript, delta int) (int, bool) {
	layout := content.Layout()
	count := content.MatchCount(layout)
	if count == 0 {
		return 0, false
	}
	index := (content.CurrentMatch(layout) + delta) % count
	if index < 0 {
		index += count
	}
	return index, content.RevealMatch(index)
}

func (s *readingSearch) Close() {
	s.once.Do(func() {
		s.mu.Lock()
		if s.current != nil {
			s.current.cancel()
		}
		close(s.stop)
		s.mu.Unlock()
		<-s.done
	})
}

func (s *readingSearch) run() {
	defer close(s.done)
	defer close(s.results)
	for {
		select {
		case <-s.stop:
			return
		case request := <-s.requests:
			layout := request.layout
			result, err := base.Scan(request.context, base.ScanConfig{Query: request.query, Rows: layout.Rows(layout.StartRow(), layout.Height()), StartRow: layout.StartRow()})
			s.publish(readingSearchResult{Result: result, Err: err, request: request})
		}
	}
}

func (s *readingSearch) publish(result readingSearchResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != result.request || result.request.context.Err() != nil {
		return
	}
	select {
	case <-s.results:
	default:
	}
	s.results <- result
}
