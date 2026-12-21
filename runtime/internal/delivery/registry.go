package delivery

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"reflect"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type Registry struct {
	byName map[Name]*Method
	names  []Name
}

type Method struct {
	Meta         MethodMeta
	invoke       func(*Handler, context.Context, any) rawResult
	prepare      func(*Handler, context.Context, any) (*Method, error)
	ownedReplay  ownedReplay
	dispatchLoss error
	plugin       plugins.Call
}

type rawResult struct {
	value  any
	events iter.Seq2[any, error]
	err    error
}

func newRegistry() *Registry {
	return &Registry{byName: make(map[Name]*Method)}
}

func (r *Registry) add(meta MethodMeta, invoke func(*Handler, context.Context, any) rawResult) *Method {
	if err := meta.Validate(); err != nil {
		panic("operation: invalid method registration: " + err.Error())
	}
	if _, exists := r.byName[meta.Name]; exists {
		panic(fmt.Sprintf("operation: method %q is registered twice", meta.Name))
	}
	method := &Method{Meta: cloneMethodMeta(meta), invoke: invoke}
	r.byName[meta.Name] = method
	r.names = append(r.names, meta.Name)
	return method
}

func (r *Registry) lookup(name Name) (*Method, bool) {
	method, ok := r.byName[name]
	return method, ok
}

func (r *Registry) Streams(name Name) bool {
	method, found := r.lookup(name)
	return found && method.Meta.Kind == KindStream
}

func (r *Registry) HasUnaryQuery(name string) bool {
	method, found := r.lookup(Name(name))
	return found && method.Meta.Kind == kindUnary && method.Meta.Operation == OperationQuery
}

func (r *Registry) Metas() []MethodMeta {
	out := make([]MethodMeta, 0, len(r.names))
	for _, name := range r.names {
		out = append(out, cloneMethodMeta(r.byName[name].Meta))
	}
	return out
}

func cloneMethodMeta(meta MethodMeta) MethodMeta {
	meta.Errors = slices.Clone(meta.Errors)
	meta.CapabilityRules = cloneCapabilityRules(meta.CapabilityRules)
	meta.Acknowledgement = slices.Clone(meta.Acknowledgement)
	meta.Materializes = slices.Clone(meta.Materializes)
	return meta
}

func cloneCapabilityRules(rules []CapabilityRule) []CapabilityRule {
	out := slices.Clone(rules)
	for index := range out {
		out[index].When = slices.Clone(out[index].When)
		out[index].Requires = slices.Clone(out[index].Requires)
	}
	return out
}

func (r *Registry) StreamMethods() []string {
	var out []string
	for _, name := range r.names {
		if r.byName[name].Meta.Kind == KindStream {
			out = append(out, name.String())
		}
	}
	return out
}

func (r *Registry) query[Params, Response any](meta MethodMeta, call func(*Handler, context.Context, Params) (Response, error)) {
	meta.Operation = OperationQuery
	meta.Idempotency = idempotencyNone
	r.registerUnary(meta, call)
}

func (r *Registry) runCommand[Params, Response any](meta MethodMeta, call func(*Handler, context.Context, Params) (Response, error)) {
	meta.Operation = OperationCommand
	meta.Idempotency = IdempotencyOwnerRun
	r.registerUnary(meta, call)
}

// The endpoint only dispatches a value inspected or decoded as Meta.Params.
func (r *Registry) external[Params any](meta MethodMeta, loss protocol.ProblemKind, settle func(*Handler, context.Context, Params, keyedCall) protocol.OperationResult) {
	if protocol.ProblemScope(loss.Code()) == protocol.ProblemMethod && !slices.Contains(meta.Errors, loss) {
		meta.Errors = append(slices.Clone(meta.Errors), loss)
	}
	r.command(meta, settle).dispatchLoss = loss
}

// Register a single invocation path for each kind of receipt owner.
func (r *Registry) command[Params any](
	meta MethodMeta,
	settle func(*Handler, context.Context, Params, keyedCall) protocol.OperationResult,
) *Method {
	meta.Kind = kindUnary
	meta.Operation = OperationCommand
	meta.Idempotency = idempotencyOwnerRuntime
	meta.Pagination = paginationNone
	meta.Params = reflect.TypeFor[Params]()
	method := r.add(meta, nil)
	method.ownedReplay = func(handler *Handler, ctx context.Context, parameters any, call keyedCall) protocol.OperationResult {
		return settle(handler, ctx, parameters.(Params), call)
	}
	return method
}

func (r *Registry) registerUnary[Params, Response any](meta MethodMeta, call func(*Handler, context.Context, Params) (Response, error)) {
	meta.Kind = kindUnary
	meta.Params = reflect.TypeFor[Params]()
	meta.Result = reflect.TypeFor[Response]()
	pagination, err := paginationOf(meta.Params, meta.Result)
	if err != nil {
		panic(fmt.Sprintf("operation: %s has invalid pagination shapes: %v", meta.Name, err))
	}
	meta.Pagination = pagination
	r.add(meta, func(handler *Handler, ctx context.Context, parameters any) rawResult {
		value, err := call(handler, ctx, parameters.(Params))
		return rawResult{value: value, err: err}
	})
}

func (r *Registry) subscription[Params, Ack, Event any](
	meta MethodMeta,
	call func(*Handler, context.Context, Params) (Ack, iter.Seq2[Event, error], error),
) {
	meta.Kind = KindStream
	meta.Operation = OperationSubscription
	meta.Idempotency = idempotencyNone
	meta.Params = reflect.TypeFor[Params]()
	meta.Result = reflect.TypeFor[Ack]()
	meta.Event = reflect.TypeFor[Event]()
	meta.Pagination = paginationNone
	r.add(meta, func(handler *Handler, ctx context.Context, parameters any) rawResult {
		ack, events, err := call(handler, ctx, parameters.(Params))
		return rawResult{value: ack, events: eraseEventType(events), err: err}
	})
}

func eraseEventType[Event any](events iter.Seq2[Event, error]) iter.Seq2[any, error] {
	if events == nil {
		return nil
	}
	return func(yield func(any, error) bool) {
		for event, err := range events {
			if err != nil {
				yield(nil, err)
				return
			}
			if !yield(event, nil) {
				return
			}
		}
	}
}

const (
	cursorField     = "cursor"
	limitField      = "limit"
	itemsField      = "items"
	nextCursorField = "next"
)

func paginationOf(params, result reflect.Type) (PaginationKind, error) {
	if params == nil {
		return paginationNone, errors.New("params type is required")
	}
	if err := protocol.ValidateWireType(params); err != nil {
		return paginationNone, fmt.Errorf("invalid params declaration: %w", err)
	}
	params = protocol.WireBaseType(params)
	if params.Kind() != reflect.Struct {
		return paginationNone, fmt.Errorf("params must declare a JSON object, got %s", params)
	}
	page, err := isPageResult(result)
	if err != nil {
		return paginationNone, err
	}
	cursor, hasCursor := protocol.WireFieldNamed(params, cursorField)
	limit, hasLimit := protocol.WireFieldNamed(params, limitField)
	kind := paginationCursor
	if !page && hasCursor {
		// A summary may contain one required page alongside totals. Its cursor
		// belongs to that collection, not to the summary itself.
		for _, field := range protocol.WireFields(result) {
			if field.Optional || field.Type.Kind() != reflect.Struct {
				continue
			}
			nested, err := isPageResult(field.Type)
			if err != nil {
				return paginationNone, err
			}
			if !nested {
				continue
			}
			if page {
				return paginationNone, fmt.Errorf("%s has ambiguous nested cursor results", params)
			}
			kind = paginationNestedCursor
			page = true
		}
	}
	switch {
	case !page && hasCursor:
		return paginationNone, fmt.Errorf("%s has a cursor request field but its result is not a page", params)
	case !page:
		return paginationNone, nil
	case !hasCursor || !hasLimit:
		return paginationNone, fmt.Errorf("%s has a page result and must declare cursor and limit", params)
	case cursor.Type.Kind() != reflect.String || !cursor.Optional:
		return paginationNone, fmt.Errorf("%s.cursor must be an optional string", params)
	case limit.Type.Kind() != reflect.Pointer || limit.Type.Elem().Kind() != reflect.Int || !limit.Optional:
		return paginationNone, fmt.Errorf("%s.limit must be a pointer-backed optional int", params)
	default:
		return kind, nil
	}
}

func isPageResult(result reflect.Type) (bool, error) {
	if result == nil {
		return false, nil
	}
	if err := protocol.ValidateWireType(result); err != nil {
		return false, fmt.Errorf("invalid result declaration: %w", err)
	}
	result = protocol.WireBaseType(result)
	nextCursor, hasNextCursor := protocol.WireFieldNamed(result, nextCursorField)
	items, hasItems := protocol.WireFieldNamed(result, itemsField)
	// A next action is not a collection continuation. A cursor in the
	// request still requires both page fields.
	if !hasNextCursor || !hasItems {
		return false, nil
	}
	switch {
	case items.Type.Kind() != reflect.Slice || items.Optional:
		return false, fmt.Errorf("%s.items must be a required array", result)
	case nextCursor.Type.Kind() != reflect.String || !nextCursor.Optional:
		return false, fmt.Errorf("%s.next must be an optional string", result)
	default:
		return true, nil
	}
}

func Contract() *Registry { return contract }
