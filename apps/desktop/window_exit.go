package main

import (
	"crypto/rand"
	"errors"
	"sync"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
)

// Wails must keep the current document alive while it delivers the original
// Frame exit proofs. Permission to leave the window is not a proof of release.
type windowExit struct {
	mu      sync.Mutex
	armed   bool
	request string
	resume  func()
}

func (d *DesktopHost) GuardWindowExit() {
	d.windowExit.mu.Lock()
	defer d.windowExit.mu.Unlock()
	d.windowExit.armed = true
}

func (w *windowExit) hold(resume func()) (bridge.WindowExitRequest, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.armed {
		return bridge.WindowExitRequest{}, false
	}
	w.request, w.resume = rand.Text(), resume
	return bridge.WindowExitRequest{ID: w.request}, true
}

func (w *windowExit) discard() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.armed, w.request, w.resume = false, "", nil
}

func (d *DesktopHost) ContinueWindowExit(id string) error {
	w := &d.windowExit
	w.mu.Lock()
	if w.resume == nil || id != w.request {
		w.mu.Unlock()
		return bridge.Reject(bridge.InvalidArgs, errors.New("desktop host: window exit request is no longer current"))
	}
	resume := w.resume
	w.armed, w.request, w.resume = false, "", nil
	w.mu.Unlock()
	go resume()
	return nil
}
