package operation

import (
	"context"
	"crypto/rand"
	"sync"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

type requestIDKey struct{}
type commandOriginKey struct{}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// A command's originating request is evidence, never part of the replay fingerprint.
type CommandOrigin struct {
	Method, RequestID                string
	PluginKey, PluginID, Fingerprint string
}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func Originate(ctx context.Context, method string) context.Context {
	id := RequestID(ctx)
	if id == "" {
		id = rand.Text()
	}
	return context.WithValue(ctx, commandOriginKey{}, CommandOrigin{Method: method, RequestID: id})
}

func BindPlugin(ctx context.Context, key, id, fingerprint string) context.Context {
	origin := OriginatingCommand(ctx)
	origin.PluginKey = key
	origin.PluginID = id
	origin.Fingerprint = fingerprint
	return context.WithValue(ctx, commandOriginKey{}, origin)
}

func OriginatingCommand(ctx context.Context) CommandOrigin {
	origin, _ := ctx.Value(commandOriginKey{}).(CommandOrigin)
	return origin
}

// A single read of the key and the fact it owns. Payload is populated only for
// local replay records.
type CommandEvidence struct {
	External                                bool
	Answered                                []transcript.Item
	CancelTarget                            run.Run
	CancelReason                            string
	Expired                                 bool
	Method, RequestID, Fingerprint          string
	DecidedAt, LookupUntil                  time.Time
	Payload                                 []byte
	RunID, SessionID, UserItemID, SegmentID string
	HistoryID                               string
	InputSequence                           int64
	InputAcceptedAt                         time.Time
	RunOperation                            string
	Removed                                 bool
	Plugin                                  *plugin.Command
	RetiredAt                               time.Time
}

// AwaitedDispatch names the dispatch that can still bring the result of the
// command under key. It is empty once the result is recorded.
func (e CommandEvidence) AwaitedDispatch(key string) string {
	switch {
	case e.External && len(e.Payload) == 0:
		return key
	case e.Plugin != nil && e.Plugin.Snapshot().Phase == plugin.CommandDispatched:
		return e.Plugin.Snapshot().ID()
	default:
		return ""
	}
}

func (e CommandEvidence) Retired() bool { return e.Plugin != nil && e.Plugin.Retired() }

// Wakeups only invalidate reads. A subscriber must re-read the committed key
// after every wakeup, including wakeups caused by other commands.
type CommandChanges struct {
	mu     sync.Mutex
	next   chan struct{}
	active map[string]chan struct{}
}

func (c *CommandChanges) NextCommandChange() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.next == nil {
		c.next = make(chan struct{})
	}
	return c.next
}

func (c *CommandChanges) CommandsChanged() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.signalLocked()
}

func (c *CommandChanges) signalLocked() {
	if c.next != nil {
		close(c.next)
		c.next = nil
	}
}

// A live delivery is evidence of progress only while its invocation owns
// execution. On restart a dispatched route alone cannot prove that.
func (c *CommandChanges) TrackDispatch(key string) func() {
	c.mu.Lock()
	if c.active == nil {
		c.active = make(map[string]chan struct{})
	}
	done := make(chan struct{})
	c.active[key] = done
	c.signalLocked()
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		close(done)
		delete(c.active, key)
		c.signalLocked()
	}
}

func (c *CommandChanges) ActiveDispatch(key string) <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.active[key]
}
