package main

import (
	"context"
	"database/sql"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"slices"
	"sync"

	frame "github.com/Tangerg/frame/sdk/go"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/sqljson"

	"github.com/Tangerg/frame/runtime/sqlite"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/embedding"
	"github.com/Tangerg/scope/models/catalog"
	otelchat "github.com/Tangerg/scope/otel/chat"
)

type inputTokenCounter interface {
	CountInputTokens(context.Context, *chat.Request) (int64, error)
}

type clientKind string

const (
	chatClient      clientKind = "chat"
	embeddingClient clientKind = "embedding"
)

type client struct {
	modelID string
	chat    chat.Model
	stream  chat.Streamer
	count   inputTokenCounter
	embed   embedding.Model
	calls   sync.RWMutex
}

type store struct {
	db      sqlite.Database
	mu      sync.Mutex
	retired bool
	clients map[modelprovider.HandleID]*client
}

const refusalModelUnavailable = "model_unavailable"

var errClientStoreRetired = errors.New("model provider: client store is retired")

var storedSpecification = sqljson.New[modelprovider.Open]("specification")

func openStore(ctx context.Context, path string) (*store, error) {
	db, err := sqlite.OpenSchema(ctx, path, []string{
		pluginstorage.CommandsSchema,
		// A chat outlives its handles, because a waiting Run opens it again.
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS constructions (original TEXT PRIMARY KEY, kind TEXT NOT NULL CHECK(kind IN ('%s','%s')), %s)`, chatClient, embeddingClient, storedSpecification.Definition()),
		`CREATE TABLE IF NOT EXISTS handles (id TEXT PRIMARY KEY, original TEXT NOT NULL REFERENCES constructions(original) ON DELETE CASCADE)`,
	})
	if err != nil {
		return nil, err
	}
	return &store{db: db, clients: make(map[modelprovider.HandleID]*client)}, nil
}

func constructClient(ctx context.Context, kind clientKind, input modelprovider.Open) (*client, error) {
	spec, err := newClientSpec(input.Connection)
	if err != nil {
		return nil, err
	}
	result := &client{modelID: input.Model}
	if kind == embeddingClient {
		result.embed, err = spec.openEmbedding(ctx, input.Model)
		return result, err
	}
	raw, err := spec.openChat(ctx, input.Model)
	if err != nil {
		return nil, err
	}
	middleware, err := otelchat.NewMiddleware(otelchat.MiddlewareConfig{Provider: input.Connection.Provider})
	if err != nil {
		return nil, err
	}
	result.chat = middleware.Call(raw)
	if stream, ok := raw.(chat.Streamer); ok {
		result.stream = middleware.Stream(stream)
	}
	result.count, _ = raw.(inputTokenCounter)
	return result, nil
}

// openClient opens what the invocation itself constructs.
func openClient[R interface{ Validate() error }](ctx context.Context, s *store, kind clientKind, invocation frame.Invocation, input modelprovider.Open, project func(modelprovider.Handle, *client) R) (R, error) {
	return pluginstorage.Invoke(ctx, s.db, invocation, nil, func(ctx context.Context) (pluginstorage.CommandPlan[R], error) {
		return planHandle(ctx, s, kind, pluginsdk.CommandID(invocation.CommandID()), input, project)
	})
}

func (s *store) reopenChat(ctx context.Context, invocation frame.Invocation, input modelprovider.Reopen) (modelprovider.Chat, error) {
	return pluginstorage.Invoke(ctx, s.db, invocation, nil, func(ctx context.Context) (plan pluginstorage.CommandPlan[modelprovider.Chat], err error) {
		if err := input.Validate(); err != nil {
			return plan, err
		}
		var specification modelprovider.Open
		err = s.db.Executor(ctx).QueryRowContext(ctx, `SELECT specification FROM constructions WHERE original=? AND kind=?`, input.Original, chatClient).
			Scan(storedSpecification.Into(&specification))
		if errors.Is(err, sql.ErrNoRows) {
			return plan, errors.New("model provider: the original chat was never opened")
		}
		if err != nil {
			return plan, err
		}
		return planHandle(ctx, s, chatClient, input.Original, specification, func(handle modelprovider.Handle, client *client) modelprovider.Chat {
			return chatProjection(handle, client, specification, input.Original)
		})
	})
}

// planHandle gives a construction a new handle. Commands never publish into the
// in-memory cache, so a close cannot be overtaken by a late publication of the
// client it retired.
func planHandle[R interface{ Validate() error }](ctx context.Context, s *store, kind clientKind, original pluginsdk.CommandID, specification modelprovider.Open, project func(modelprovider.Handle, *client) R) (plan pluginstorage.CommandPlan[R], err error) {
	created, err := constructClient(ctx, kind, specification)
	if err != nil {
		return plan, &frame.Refusal{Code: refusalModelUnavailable, Message: "model provider: client construction was refused"}
	}
	id, err := modelprovider.NewHandleID()
	if err != nil {
		return plan, err
	}
	result := project(modelprovider.Handle{ID: id}, created)
	if err := result.Validate(); err != nil {
		return plan, err
	}
	return pluginstorage.NewCommandPlan(result, func(ctx context.Context) error {
		connection := s.db.Executor(ctx)
		if _, err := connection.ExecContext(ctx, `INSERT INTO constructions(original,kind,specification) VALUES(?,?,?) ON CONFLICT(original) DO NOTHING`, original, kind, storedSpecification.Of(specification)); err != nil {
			return err
		}
		_, err := connection.ExecContext(ctx, `INSERT INTO handles(id,original) VALUES(?,?)`, id, original)
		return err
	})
}

func (s *store) acquire(ctx context.Context, handle modelprovider.Handle, kind clientKind) (*client, func(), error) {
	if err := handle.Validate(); err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.retired {
		return nil, nil, errClientStoreRetired
	}
	var specification modelprovider.Open
	err := s.db.Read(ctx, func(reader sqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT specification FROM handles JOIN constructions USING(original) WHERE id=? AND kind=?`, handle.ID, kind).
			Scan(storedSpecification.Into(&specification))
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, errors.New("model provider: captured client is unavailable")
	}
	if err != nil {
		return nil, nil, err
	}
	entry := s.clients[handle.ID]
	if entry == nil {
		entry, err = constructClient(ctx, kind, specification)
		if err != nil {
			return nil, nil, err
		}
		s.clients[handle.ID] = entry
	}
	if !entry.calls.TryRLock() {
		return nil, nil, errors.New("model provider: captured client is retiring")
	}
	return entry, entry.calls.RUnlock, nil
}

func (s *store) closeClient(ctx context.Context, invocation frame.Invocation, closing modelprovider.Handle) (struct{}, error) {
	s.mu.Lock()
	if entry := s.clients[closing.ID]; entry != nil {
		// Join this handle before opening a write transaction so other calls can settle.
		s.mu.Unlock()
		entry.calls.Lock()
		defer entry.calls.Unlock()
		s.mu.Lock()
	}
	defer s.mu.Unlock()
	if s.retired {
		return struct{}{}, errClientStoreRetired
	}
	result, err := pluginstorage.Invoke(ctx, s.db, invocation, nil, func(context.Context) (pluginstorage.CommandPlan[struct{}], error) {
		if err := closing.Validate(); err != nil {
			return pluginstorage.CommandPlan[struct{}]{}, &frame.Refusal{Code: pluginsdk.InvalidInputCode, Message: "model provider: invalid handle"}
		}
		return pluginstorage.NewCommandPlan(struct{}{}, func(ctx context.Context) error {
			connection := s.db.Executor(ctx)
			// Nothing opens an embedding again, so its key does not stay behind.
			if _, err := connection.ExecContext(ctx, `DELETE FROM constructions WHERE kind=? AND original=(SELECT original FROM handles WHERE id=?)`, embeddingClient, closing.ID); err != nil {
				return err
			}
			_, err := connection.ExecContext(ctx, `DELETE FROM handles WHERE id=?`, closing.ID)
			return err
		})
	})
	if err == nil {
		delete(s.clients, closing.ID)
	}
	return result, err
}

// receipts answers for the commands that open or close a client. An exchange
// leaves nothing behind, because Runtime owns the conversation, so nobody can
// tell how an interrupted one ended.
type receipts struct {
	pluginstorage.ReceiptStore
	exchanges []string
}

func (r receipts) Read(ctx context.Context, request pluginsdk.ReceiptRequest) (jsontext.Value, bool, error) {
	if slices.Contains(r.exchanges, request.Method) {
		return nil, true, nil
	}
	return r.ReceiptStore.Read(ctx, request)
}

func (r receipts) Refuse(ctx context.Context, command frame.Invocation, refusal *frame.Refusal) error {
	if slices.Contains(r.exchanges, command.Member()) {
		return nil
	}
	return r.ReceiptStore.Refuse(ctx, command, refusal)
}

func (s *store) Close() error {
	s.mu.Lock()
	s.retired = true
	entries := make([]*client, 0, len(s.clients))
	for _, entry := range s.clients {
		entries = append(entries, entry)
	}
	s.mu.Unlock()
	for _, entry := range entries {
		entry.calls.Lock()
		entry.calls.Unlock()
	}
	return s.db.Close()
}

func chatProjection(handle modelprovider.Handle, client *client, input modelprovider.Open, original pluginsdk.CommandID) modelprovider.Chat {
	result := modelprovider.Chat{Handle: handle, Original: original, Provider: input.Connection.Provider, Model: input.Model, Streaming: client.stream != nil, TokenCounting: client.count != nil}
	if metadata, ok := catalog.LookupModel(input.Connection.Provider, input.Model); ok {
		result.Metadata = &metadata
	}
	return result
}
