package main

import (
	"context"
	"database/sql"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"sync"

	frame "github.com/Tangerg/frame/sdk/go"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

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

type clientConstruction struct {
	handle   modelprovider.Handle
	kind     clientKind
	snapshot []byte
	client   *client
}

const refusalModelUnavailable = "model_unavailable"

var errClientStoreRetired = errors.New("model provider: client store is retired")

func openStore(ctx context.Context, path string) (*store, error) {
	db, err := sqlite.OpenSchema(ctx, path, []string{
		pluginstorage.CommandsSchema,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS clients (id TEXT PRIMARY KEY, kind TEXT NOT NULL CHECK(kind IN ('%s','%s')), snapshot TEXT CHECK(snapshot IS NULL OR json_valid(snapshot)))`, chatClient, embeddingClient),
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

// Commands never publish into the in-memory cache, so a close cannot be overtaken
// by a late publication of the client it retired.
func openClient[R interface{ Validate() error }](ctx context.Context, s *store, kind clientKind, invocation frame.Invocation, input modelprovider.Open, project func(modelprovider.Handle, *client) R) (R, error) {
	return pluginstorage.Invoke(ctx, s.db, invocation, nil, func(ctx context.Context) (pluginstorage.CommandPlan[R], error) {
		construction, err := prepareClient(ctx, kind, input)
		if err != nil {
			return pluginstorage.CommandPlan[R]{}, err
		}
		result := project(construction.handle, construction.client)
		if err := result.Validate(); err != nil {
			return pluginstorage.CommandPlan[R]{}, err
		}
		return pluginstorage.NewCommandPlan(result, func(ctx context.Context) error {
			return construction.insert(ctx, s.db)
		})
	})
}

func prepareClient(ctx context.Context, kind clientKind, input modelprovider.Open) (clientConstruction, error) {
	created, err := constructClient(ctx, kind, input)
	if err != nil {
		return clientConstruction{}, &frame.Refusal{Code: refusalModelUnavailable, Message: "model provider: client construction was refused"}
	}
	id, err := modelprovider.NewHandleID()
	if err != nil {
		return clientConstruction{}, err
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return clientConstruction{}, err
	}
	return clientConstruction{handle: modelprovider.Handle{ID: id}, kind: kind, snapshot: encoded, client: created}, nil
}

func (c clientConstruction) insert(ctx context.Context, db sqlite.Database) error {
	_, err := db.Executor(ctx).ExecContext(ctx, `INSERT INTO clients(id,kind,snapshot) VALUES(?,?,?)`, c.handle.ID, string(c.kind), string(c.snapshot))
	return err
}

func (s *store) reopenChat(ctx context.Context, originalMethod string, invocation frame.Invocation, input modelprovider.Reopen) (modelprovider.Chat, error) {
	return pluginstorage.Invoke(ctx, s.db, invocation, nil, func(ctx context.Context) (pluginstorage.CommandPlan[modelprovider.Chat], error) {
		if err := input.Validate(); err != nil {
			return pluginstorage.CommandPlan[modelprovider.Chat]{}, err
		}
		original, specification, err := s.originalChat(ctx, originalMethod, input.Original)
		if err != nil {
			return pluginstorage.CommandPlan[modelprovider.Chat]{}, err
		}
		construction, err := prepareClient(ctx, chatClient, specification)
		if err != nil {
			return pluginstorage.CommandPlan[modelprovider.Chat]{}, err
		}
		restored := chatProjection(construction.handle, construction.client, specification, original.Original)
		if err := original.ValidateReopen(restored); err != nil {
			return pluginstorage.CommandPlan[modelprovider.Chat]{}, err
		}
		return pluginstorage.NewCommandPlan(restored, func(ctx context.Context) error {
			return construction.insert(ctx, s.db)
		})
	})
}

func (s *store) originalChat(ctx context.Context, originalMethod string, originalID pluginsdk.CommandID) (modelprovider.Chat, modelprovider.Open, error) {
	var storedMethod, snapshot string
	var reply []byte
	if err := s.db.Executor(ctx).QueryRowContext(ctx, `SELECT method,business_input_json,reply FROM commands WHERE id=?`, originalID).Scan(&storedMethod, &snapshot, &reply); err != nil {
		return modelprovider.Chat{}, modelprovider.Open{}, err
	}
	if storedMethod != originalMethod || len(reply) == 0 {
		return modelprovider.Chat{}, modelprovider.Open{}, errors.New("model provider: original chat construction is unconfirmed")
	}
	original, err := pluginsdk.DecodeReply[modelprovider.Chat](reply)
	if err != nil || original.Original != originalID {
		return modelprovider.Chat{}, modelprovider.Open{}, errors.New("model provider: original chat construction was refused")
	}
	var specification modelprovider.Open
	if err := json.Unmarshal([]byte(snapshot), &specification, json.RejectUnknownMembers(true)); err != nil {
		return modelprovider.Chat{}, modelprovider.Open{}, err
	}
	if err := original.Validate(); err != nil || original.Model != specification.Model || original.Provider != specification.Connection.Provider {
		return modelprovider.Chat{}, modelprovider.Open{}, errors.Join(err, errors.New("model provider: original construction identity changed"))
	}
	return original, specification, nil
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
	var storedKind string
	var snapshot sql.NullString
	if err := s.db.Read(ctx, func(reader sqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT kind,snapshot FROM clients WHERE id=?`, handle.ID).Scan(&storedKind, &snapshot)
	}); err != nil {
		return nil, nil, err
	}
	if !snapshot.Valid || clientKind(storedKind) != kind {
		return nil, nil, errors.New("model provider: captured client is unavailable")
	}
	entry := s.clients[handle.ID]
	if entry == nil {
		var input modelprovider.Open
		if err := json.Unmarshal([]byte(snapshot.String), &input, json.RejectUnknownMembers(true)); err != nil {
			return nil, nil, err
		}
		var err error
		entry, err = constructClient(ctx, kind, input)
		if err != nil {
			return nil, nil, err
		}
		s.clients[handle.ID] = entry
	}
	if (kind == chatClient && entry.chat == nil) || (kind == embeddingClient && entry.embed == nil) {
		return nil, nil, errors.New("model provider: captured client is unavailable")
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
			_, err := s.db.Executor(ctx).ExecContext(ctx, `UPDATE clients SET snapshot=NULL WHERE id=?`, closing.ID)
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
