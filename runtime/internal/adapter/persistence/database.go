package persistence

import (
	"context"
	"database/sql"
	"errors"
	"sync/atomic"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

type database struct {
	store             framesqlite.Store
	owner             framesqlite.Owner
	validateDirectory func() error
}

type databaseScopeKey struct{ db *database }

type databaseScope struct {
	reader framesqlite.Reader
	writer framesqlite.Executor
	active atomic.Bool
}

func (db *database) scope(ctx context.Context) (*databaseScope, bool) {
	scope, found := ctx.Value(databaseScopeKey{db}).(*databaseScope)
	return scope, found
}

func (db *database) withReader(ctx context.Context, reader framesqlite.Reader, read func(context.Context) error) error {
	return db.withScope(ctx, &databaseScope{reader: reader}, read)
}

func (db *database) withExecutor(ctx context.Context, executor framesqlite.Executor, write func(context.Context) error) error {
	return db.withScope(ctx, &databaseScope{reader: executor, writer: executor}, write)
}

func (db *database) withScope(ctx context.Context, scope *databaseScope, work func(context.Context) error) error {
	scope.active.Store(true)
	defer scope.active.Store(false)
	return work(context.WithValue(ctx, databaseScopeKey{db}, scope))
}

func (db *database) read(ctx context.Context, read func(context.Context) error) error {
	if err := frame.ContextError(ctx); err != nil {
		return err
	}
	if original, found := db.scope(ctx); found {
		if !original.active.Load() {
			return sql.ErrTxDone
		}
		return db.withReader(ctx, original.reader, read)
	}
	return db.store.Read(ctx, func(reader framesqlite.Reader) error { return db.withReader(ctx, reader, read) })
}

func (db *database) write(ctx context.Context, write func(context.Context) error) error {
	if err := frame.ContextError(ctx); err != nil {
		return err
	}
	if original, found := db.scope(ctx); found {
		if !original.active.Load() {
			return sql.ErrTxDone
		}
		if original.writer == nil {
			return errors.New("persistence: write cannot enter a read snapshot")
		}
		return write(ctx)
	}
	if db.store.Admission().CheckAdmitted(ctx) == nil {
		return errors.New("persistence: admitted mutation requires its original transaction capability")
	}
	return db.owner.Update(ctx, func(ctx context.Context, executor framesqlite.Executor) error {
		return db.withExecutor(ctx, executor, write)
	})
}

func (db *database) independent(ctx context.Context, write func(context.Context) error) error {
	if _, active := db.scope(ctx); active {
		return errors.New("persistence: independent write cannot enter an active transaction")
	}
	return db.write(ctx, write)
}

func (db *database) connection(ctx context.Context) framesqlite.Executor {
	scope, found := db.scope(ctx)
	if !found || !scope.active.Load() {
		panic("persistence: SQL requires an active database scope")
	}
	if scope.writer != nil {
		return scope.writer
	}
	return readExecutor{Reader: scope.reader}
}

type readExecutor struct{ framesqlite.Reader }

func (readExecutor) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errors.New("persistence: write cannot enter a read snapshot")
}

func scopedValue[T any](ctx context.Context, scope func(context.Context, func(context.Context) error) error, read func(context.Context) (T, error)) (value T, err error) {
	err = scope(ctx, func(ctx context.Context) error { value, err = read(ctx); return err })
	return
}

func scopedPair[A, B any](ctx context.Context, scope func(context.Context, func(context.Context) error) error, read func(context.Context) (A, B, error)) (a A, b B, err error) {
	err = scope(ctx, func(ctx context.Context) error { a, b, err = read(ctx); return err })
	return
}

func scopedTriple[A, B, C any](ctx context.Context, scope func(context.Context, func(context.Context) error) error, read func(context.Context) (A, B, C, error)) (a A, b B, c C, err error) {
	err = scope(ctx, func(ctx context.Context) error { a, b, c, err = read(ctx); return err })
	return
}
