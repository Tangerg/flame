package operation

import (
	"context"
	"crypto/rand"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"sync"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
)

type requestIDKey struct{}
type commandOriginKey struct{}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// A command's originating request is evidence, never part of the replay fingerprint.
type CommandOrigin struct {
	Method, RequestID   string
	PluginKey, PluginID string
}

func Originate(ctx context.Context, method string) context.Context {
	id, _ := ctx.Value(requestIDKey{}).(string)
	if id == "" {
		id = rand.Text()
	}
	return context.WithValue(ctx, commandOriginKey{}, CommandOrigin{Method: method, RequestID: id})
}

func BindPlugin(ctx context.Context, key, id string) context.Context {
	origin := OriginatingCommand(ctx)
	origin.PluginKey = key
	origin.PluginID = id
	return context.WithValue(ctx, commandOriginKey{}, origin)
}

func OriginatingCommand(ctx context.Context) CommandOrigin {
	origin, _ := ctx.Value(commandOriginKey{}).(CommandOrigin)
	return origin
}

// A single read of the key and the fact it owns. Payload is populated only for
// local replay records. Installed commands keep their binding and phase in Frame.
type CommandEvidence struct {
	Answered                                []transcript.Item
	Expired                                 bool
	Method, RequestID                       string
	DecidedAt, LookupUntil                  time.Time
	Payload                                 []byte
	Refusal                                 error
	RunID, SessionID, UserItemID, SegmentID string
	HistoryID                               string
	InputSequence                           int64
	InputAcceptedAt                         time.Time
	RunOperation                            string
	Removed                                 bool
	Plugin                                  *plugin.Command
	RetiredAt                               time.Time
}

type CommandReader interface {
	NextCommandChange() <-chan struct{}
	InspectCommand(context.Context, string) (CommandEvidence, bool, error)
}

// Wakeups only invalidate reads. A subscriber must re-read the committed key
// after every wakeup, including wakeups caused by other commands.
type CommandChanges struct {
	mu   sync.Mutex
	next chan struct{}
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
	if c.next != nil {
		close(c.next)
		c.next = nil
	}
}
