package bootstrap

import "sync"

// observe replaces the one delivery sink, since each Handler built over a
// Runtime takes the notices over; follow adds an in-process consumer for the
// Runtime's lifetime.
type notificationRelay[T any] struct {
	publish func(T)
	observe func(func(T))
	follow  func(func(T))
}

func newNotificationRelay[T any]() notificationRelay[T] {
	var mu sync.RWMutex
	var sink func(T)
	var followers []func(T)
	return notificationRelay[T]{
		publish: func(value T) {
			mu.RLock()
			current, following := sink, followers
			mu.RUnlock()
			for _, follower := range following {
				follower(value)
			}
			if current != nil {
				current(value)
			}
		},
		observe: func(next func(T)) {
			mu.Lock()
			sink = next
			mu.Unlock()
		},
		follow: func(next func(T)) {
			mu.Lock()
			followers = append(followers[:len(followers):len(followers)], next)
			mu.Unlock()
		},
	}
}
