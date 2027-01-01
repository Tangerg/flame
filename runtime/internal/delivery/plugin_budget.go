package delivery

import (
	json "encoding/json/v2"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framewire "github.com/Tangerg/frame/sdk/go/wire"
	"github.com/Tangerg/go-sdk/jsonrpc"
)

// Limits count an encoded professional value, including quotes and escapes.
// Reserve the largest legal address and command metadata before discovery:
// neither the caller's session nor its key is known yet.
func pluginBudget(source protocol.Source, method frame.Method) (protocol.OperationBudget, error) {
	unavailable := protocol.OperationBudget{Availability: protocol.BudgetUnavailable, Reason: protocol.ErrOperationLimited.Code()}
	name := PluginsCall
	if method.Streaming() {
		name = PluginsStream
	}
	target := framecall.Target{Scope: method.Target(), Reference: source.InstallationID}
	if target.Scope == extension.ScopeSession {
		target.Reference = strings.Repeat("\x00", identity.MaximumResourceCharacters)
	}
	call := protocol.InvocationTarget{Source: source, Operation: method.Name(), Target: target}
	options := protocol.CommandOptions{}
	if method.Kind() == frame.Command {
		options.IdempotencyKey = strings.Repeat("K", protocol.MaximumIdempotencyKeyCharacters)
		options.WaitMs = new(protocol.MaxCommandWaitMs)
	}
	id, err := jsonrpc.MakeID(strings.Repeat("\x00", protocol.MaximumRPCIDBytes))
	if err != nil {
		return unavailable, err
	}
	request, err := protocol.EncodeRPCRequest(id, string(name), protocol.CallPluginRequest{InvocationTarget: call, Input: []byte("0")}, options)
	if err != nil {
		return unavailable, err
	}
	budget, err := processValueBudget(method, target)
	if err != nil {
		return unavailable, err
	}
	budget.RequestBytes = min(budget.RequestBytes, MaxRPCBodyBytes-len(request)+len("0"))
	if budget.RequestBytes <= 0 || budget.ResponseBytes <= 0 || budget.FrameBytes <= 0 {
		return unavailable, nil
	}

	// A lookup of a refused command carries two receipts and a third
	// source. This dominates a direct success, query error, and stream
	// tail. Reserve an entire incoming Frame, even when its actual header
	// is shorter than the one used for the guaranteed value sizes.
	when := time.Date(9998, 12, 31, 23, 59, 59, 999999999, time.UTC)
	receipt := protocol.Receipt{Key: options.IdempotencyKey, Scope: strings.Repeat("s", len(operation.ReplayNamespacePrefix)+operation.ReplayNamespaceEntropyBytes*2), Method: string(name), Source: &source, Operation: method.Name(), RequestID: id.Raw().(string), DecidedAt: when, LookupUntil: when}
	refused := protocol.ProviderRefusal(protocol.PluginFailure{Source: source, Operation: method.Name(), PluginCallFailure: protocol.PluginCallFailure{Code: strings.Repeat("\\", frame.MaxNameBytes), Message: "x"}})
	decision, err := CommandDecision(receipt, nil, refused)
	if err != nil {
		return unavailable, err
	}
	lookup := protocol.CommandLookup{Key: receipt.Key, State: protocol.LookupAccepted, Receipt: &receipt, Decision: decision, Body: &protocol.CommandBody{State: protocol.BodyIncluded}, Outcome: decision.State}
	for _, value := range []any{lookup, protocol.PluginStart{InvocationTarget: call, Receipt: &receipt}} {
		message, err := protocol.NewRPCResult(id, value)
		if err != nil {
			return unavailable, err
		}
		body, err := jsonrpc.EncodeMessage(message)
		if err != nil {
			return unavailable, err
		}
		if len(body)+framewire.MaxFrameBytes() > protocol.MaximumMessageBytes {
			return unavailable, nil
		}
	}
	return budget, nil
}

// Frame's process profile counts the LF. Its public WIRE contract embeds
// JSON directly. Size the fixed members with worst-case escaped names and
// the longest decimal request ID; the service owns the variable member.
func processValueBudget(method frame.Method, target framecall.Target) (protocol.OperationBudget, error) {
	id := strconv.FormatUint(math.MaxUint64, 10)
	token := strings.Repeat("\\", frame.MaxNameBytes)
	params := map[string]any{"handle": token, "member": method.Name(), "input": 0, "invocation": framecall.Invocation{ID: token, Parent: token, Origin: framecall.Origin(token), Target: target}}
	if method.Kind() == frame.Command {
		params["commandID"] = strings.Repeat("\x00", frame.MaxCommandIDCharacters)
	}
	if method.Streaming() {
		params["stream"] = token
	}
	budget := protocol.OperationBudget{Availability: protocol.BudgetRestricted, Reason: "encoded_envelope"}
	wire := framewire.Current()
	type envelope struct {
		message    any
		valueBytes int
		limit      *int
	}
	refusal := &frame.Refusal{Code: token}
	parts := []envelope{
		{map[string]any{"id": id, "method": wire.Methods.Call, "params": params}, len("0"), &budget.RequestBytes},
		{map[string]any{"id": id, "result": 0}, len("0"), &budget.ResponseBytes},
		{map[string]any{"id": id, "refusal": refusal}, len(`""`), &budget.ResponseBytes},
		{map[string]any{"id": id, "method": wire.Methods.Chunk, "params": map[string]any{"stream": token, "value": 0}}, len("0"), &budget.FrameBytes},
	}
	if method.Kind() == frame.Command {
		// Receipt queries wrap both a value and a refusal in the backend's
		// original reply envelope. A direct result can fit while that read fails.
		for _, outcome := range []error{nil, refusal} {
			reply, err := pluginsdk.EncodeReply(0, outcome)
			if err != nil {
				return protocol.OperationBudget{}, err
			}
			size := len("0")
			if outcome != nil {
				size = len(`""`)
			}
			record := pluginsdk.Receipt{Reply: reply.JSON().Bytes()}
			parts = append(parts, envelope{map[string]any{"id": id, "result": record}, size, &budget.ResponseBytes})
		}
	}
	for _, part := range parts {
		encoded, err := json.Marshal(part.message)
		if err != nil {
			return protocol.OperationBudget{}, err
		}
		space := wire.MaxFrameBytes - len(encoded) - len("\n") + part.valueBytes
		if *part.limit == 0 || space < *part.limit {
			*part.limit = space
		}
	}
	return budget, nil
}
