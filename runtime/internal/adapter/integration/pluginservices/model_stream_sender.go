package pluginservices

import (
	"errors"
	"iter"

	"github.com/Tangerg/scope/core/chat"
)

var errStreamAbandoned = errors.New("managed plugin: stream consumer stopped")

// Defer the one failure yield until the model and its leases have closed.
// A consumer that stopped or panicked must never be called again.
type modelStreamSender struct {
	yield   func(*chat.ResponseDelta, error) bool
	stopped bool
	failure error
}

func (s *modelStreamSender) relay(source iter.Seq2[*chat.ResponseDelta, error]) {
	if source == nil {
		s.fail(chat.ErrNilStream)
		return
	}
	for delta, err := range source {
		if err != nil {
			s.fail(err)
			return
		}
		if !s.send(delta) {
			return
		}
	}
}

func (s *modelStreamSender) send(delta *chat.ResponseDelta) bool {
	if s.stopped || s.failure != nil {
		return false
	}
	s.stopped = true
	s.stopped = !s.yield(delta, nil)
	return !s.stopped
}

func (s *modelStreamSender) fail(err error) {
	s.failure = errors.Join(s.failure, err)
}

func (s *modelStreamSender) finish() {
	if !s.stopped && s.failure != nil {
		s.stopped = true
		s.yield(nil, s.failure)
	}
}
