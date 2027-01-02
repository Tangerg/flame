package main

import (
	"context"
	"time"
)

// drawingInterval keeps a busy program from being drawn more often than a
// client can show.
const drawingInterval = 16 * time.Millisecond

// viewer is a person who watches a terminal of the model and can type in it.
// Leaving it closes nothing.
type viewer struct {
	program *program
	drawn   chan uint64
}

// stream draws the screen for the client, one change after the other. A client
// that falls behind gets the latest screen instead of everything in between.
func (v *viewer) stream(ctx context.Context, emit func(event) error) {
	var shown drawing
	var sequence uint64
	for {
		running := v.program.running()
		change, changed := v.program.screen.redraw(&shown)
		if change.Type != "" {
			sequence++
			change.Seq = sequence
			if emit(change) != nil || sequence == 1 && emit(event{Type: eventReady}) != nil || !v.await(ctx, sequence) {
				return
			}
			continue
		}
		if !running {
			_ = emit(event{Type: eventExit, ExitCode: new(v.program.code)})
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-v.program.ended:
			continue
		case <-changed:
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(drawingInterval):
		}
	}
}

func (v *viewer) await(ctx context.Context, sequence uint64) bool {
	for {
		select {
		case <-ctx.Done():
			return false
		case drawn := <-v.drawn:
			if drawn == sequence {
				return true
			}
		}
	}
}

func (v *viewer) input(_ context.Context, p packet) (event, error) {
	switch p.Type {
	case packetAck:
		select {
		case v.drawn <- p.Seq:
			return event{}, nil
		default:
			return event{}, errInvalidPacket
		}
	case packetInput:
		return event{}, v.program.interrupt(p.Data)
	case packetResize:
		if !terminalSize(p) {
			return event{}, reject(invalidPacket, "invalid terminal size")
		}
		return event{}, v.program.resize(p.Width, p.Height)
	default:
		return event{}, reject(invalidPacket, "unsupported terminal action")
	}
}

func (v *viewer) close() error { return nil }
