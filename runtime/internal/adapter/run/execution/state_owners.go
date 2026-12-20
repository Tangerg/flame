package execution

import (
	"sync"
	"time"
)

type interactionSegmentClock struct {
	mu        sync.Mutex
	startedAt time.Time
}

func (i *interactionSegmentClock) start() {
	i.mu.Lock()
	i.startedAt = time.Now().UTC()
	i.mu.Unlock()
}

func (i *interactionSegmentClock) duration(processStartedAt, finishedAt time.Time) time.Duration {
	i.mu.Lock()
	segmentStartedAt := i.startedAt
	i.mu.Unlock()
	return interactionSegmentDuration(processStartedAt, segmentStartedAt, finishedAt)
}
