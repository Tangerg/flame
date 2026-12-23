package delivery

import (
	"context"
	"reflect"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Frame owns the original effect. Reserve the key before entering Frame,
// record only public evidence and revalidate the same operation for a
// direct reply. Neither a Realm credential nor a Use is a replay body.
func registerRealmCommand[P, T any](registry *Registry, name Name, goName string, run func(*Handler, context.Context, P) (*T, error), failures ...protocol.ProblemKind) {
	codes := append([]protocol.ProblemKind{protocol.ErrRealmInvalid, protocol.ErrRecoveryRequired}, failures...)
	meta := MethodMeta{Name: name, GoName: goName, Result: reflect.TypeFor[*T](), CapabilityRules: requires(protocol.FeaturePlugins), Errors: codes}
	registry.command(meta, func(s *Handler, ctx context.Context, in P, call keyedCall) protocol.OperationResult {
		var value *T
		invoke := func() error {
			var err error
			value, err = run(s, ctx, in)
			if err != nil {
				return err
			}
			return call.method.Meta.ValidateResult(value)
		}
		payload, err := call.replay.InvokeDeferred(ctx, call.key, call.fingerprint, call.admit, func(c *operation.DeferredCompletion) ([]byte, error) {
			return nil, c.Stage(ctx, operation.LocalSettlement, func(context.Context) ([]byte, error) { return []byte(name), nil })
		}, func(_ []byte, recovering bool) ([]byte, error) {
			if err := invoke(); err != nil {
				if ctx.Err() != nil {
					return nil, context.Cause(ctx)
				}
				return encodeAcknowledgement(err)
			}
			if ref, secret := realmReference(value); secret {
				return encodeStoredOutcome(protocol.OperationResult{Value: ref})
			}
			return encodeAtomicResult(call.method, value)
		})
		if err != nil || name == HostSeal {
			return call.result(ctx, payload, err)
		}
		var recorded storedOutcome
		if err := decodeStoredJSON(payload, &recorded); err != nil {
			return failed(projectError(err))
		}
		if recorded.Problem != nil {
			return call.result(ctx, payload, nil)
		}
		var expected protocol.Ref
		if err := decodeStoredJSON(recorded.Value, &expected); err != nil {
			return failed(projectError(err))
		}
		if value == nil {
			if err := invoke(); err != nil {
				return failed(projectError(err))
			}
		}
		if actual, ok := realmReference(value); !ok || actual != expected {
			return failed(projectError(protocol.ErrRecoveryRequired))
		}
		return protocol.OperationResult{Value: value}
	})
}

func realmReference(value any) (protocol.Ref, bool) {
	switch result := value.(type) {
	case *protocol.RealmOpened:
		return protocol.Ref{Type: "Realm", ID: string(result.Realm.ID)}, true
	case *protocol.Use:
		return protocol.Ref{Type: "Use", ID: result.Acquired.ID}, true
	default:
		return protocol.Ref{}, false
	}
}
