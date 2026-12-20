package client

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/go-sdk/jsonrpc"
	"github.com/Tangerg/sse"
	"golang.org/x/text/encoding"
	"golang.org/x/text/transform"
)

type TransportError struct {
	StatusCode int
	Type       string
	RequestID  string
}

func (e *TransportError) Error() string {
	return fmt.Sprintf("runtime: transport returned http %d", e.StatusCode)
}

func (e *TransportError) Is(target error) bool {
	switch target {
	case protocol.ErrIdempotencyConflict, protocol.ErrIdempotencyStoreMismatch, protocol.ErrRevisionMismatch:
		return knownTransportRefusal(e) && e.Type == protocol.HTTPProblemNamespace+target.Error()
	}
	return false
}

func (r *Client) ensureScope(ctx context.Context) error {
	if r.scope.Load() != nil {
		return nil
	}
	_, err := r.Discover(ctx, protocol.CallOptions{})
	return err
}

func (r *Client) invokeOperation(ctx context.Context, name string, parameters any, options protocol.CallMetadata) (result protocol.OperationResult, err error) {
	meta, found := lookupMethod(name)
	if !found {
		return protocol.OperationResult{}, protocol.NewFailure(protocol.ErrMethodNotFound, "unknown runtime operation")
	}
	operation, err := invocationOperation(meta, parameters)
	if err != nil {
		return protocol.OperationResult{}, err
	}
	if r.runtime != nil {
		return r.invokeFrame(ctx, meta, name, parameters, options, operation)
	}
	if name != "runtime.describe" {
		if err := r.ensureScope(ctx); err != nil {
			return protocol.OperationResult{}, err
		}
	}
	call, err := r.begin(ctx)
	if err != nil {
		return protocol.OperationResult{}, err
	}
	dispatched := false
	var body io.ReadCloser
	defer func() {
		if result.Events == nil {
			call.finish(body)
		}
		if dispatched && operation == commandOperation && err != nil && !knownTransportRefusal(err) {
			err = errors.Join(ErrAcknowledgementUnknown, err)
		}
	}()
	if name == "runtime.describe" && r.scope.Load() == nil {
		if err := r.checkRevision(call.ctx); err != nil {
			return protocol.OperationResult{}, call.readError(err)
		}
	}
	id, err := jsonrpc.MakeID(rand.Text())
	if err != nil {
		return protocol.OperationResult{}, err
	}
	request, err := r.newRPCRequest(call.ctx, id, meta, parameters, options)
	if err != nil {
		return protocol.OperationResult{}, err
	}
	if err := call.contextError(); err != nil {
		return protocol.OperationResult{}, err
	}
	dispatched = true
	response, err := r.http.Do(request)
	if err != nil {
		return protocol.OperationResult{}, call.readError(err)
	}
	body = response.Body
	if err := call.contextError(); err != nil {
		return protocol.OperationResult{}, err
	}
	if response.StatusCode != protocol.RPCCallStatus {
		mediaType, _, _ := mime.ParseMediaType(response.Header.Get(headerContentType))
		return protocol.OperationResult{}, call.readError(decodeTransportError(response, mediaType, r.maxMessageBytes))
	}
	confirmed, err := r.confirmResponse(request, response)
	if err != nil {
		return protocol.OperationResult{}, err
	}
	result, err = r.readAcknowledgement(call, response, id, meta, parameters, operation, options.IdempotencyKey)
	if discovery, ok := result.Value.(*protocol.DiscoverResponse); ok {
		if discovery.Revision != protocol.Version || discovery.Scope != confirmed {
			return protocol.OperationResult{}, invalidRemote("discovery disagrees with the HTTP connection")
		}
		if !r.scope.CompareAndSwap(nil, &confirmed) && *r.scope.Load() != confirmed {
			return protocol.OperationResult{}, invalidRemote("connection scope changed")
		}
	}
	return result, err
}

// No credentials or client metadata may leave this connection before the
// destination has advertised the only revision this build understands.
func (r *Client) checkRevision(ctx context.Context) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, r.endpoint+protocol.InfoPath, nil)
	if err != nil {
		return err
	}
	request.Header.Set(headerAccept, protocol.RPCDocumentMediaType)
	response, err := r.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	mediaType, _, _ := mime.ParseMediaType(response.Header.Get(headerContentType))
	if response.StatusCode != http.StatusOK {
		return decodeTransportError(response, mediaType, r.maxMessageBytes)
	}
	if mediaType != protocol.RPCDocumentMediaType {
		return invalidRemote("expected runtime info as json")
	}
	raw, err := readRemoteMessage(response.Body, r.maxMessageBytes)
	if err != nil {
		return err
	}
	info, err := decodeRemote[protocol.RuntimeInfo](raw)
	if err != nil {
		return err
	}
	if info.Product != "flame" || info.Revision != protocol.Version {
		return protocol.ErrRevisionMismatch
	}
	return nil
}

func (r *Client) newRPCRequest(ctx context.Context, id jsonrpc.ID, meta methodMeta, parameters any, options protocol.CallMetadata) (*http.Request, error) {
	name := meta.Name
	body, err := encodeRemoteRequest(id, name, parameters, options)
	if err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint+rpcPath, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	// A response lost after dispatch is an unknown acknowledgement. Recovery
	// belongs to the caller's retained command identity, never net/http replay.
	request.GetBody = nil
	request.Header.Set(headerMethod, name)
	request.Header.Set(headerContentType, protocol.RPCDocumentMediaType)
	accept := protocol.RPCDocumentMediaType
	if meta.Kind == streamMethod {
		accept = protocol.RPCStreamMediaType + ", " + accept
	}
	request.Header.Set(headerAccept, accept)
	if err := r.authorize(request, options.IdempotencyNamespace); err != nil {
		return nil, err
	}
	return request, nil
}

func (r *Client) readAcknowledgement(call *remoteCall, response *http.Response, id jsonrpc.ID, meta methodMeta, parameters any, operation operation, key string) (protocol.OperationResult, error) {
	mediaType, _, err := mime.ParseMediaType(response.Header.Get(headerContentType))
	if err != nil {
		return protocol.OperationResult{}, invalidRemote("response content type is invalid")
	}
	if mediaType == protocol.RPCDocumentMediaType {
		encoded, err := readRemoteMessage(response.Body, r.maxMessageBytes)
		if err != nil {
			return protocol.OperationResult{}, call.readError(err)
		}
		result, err := decodeRemoteResponse(encoded, id, meta, parameters, key, response.Header.Get(headerScope))
		if err == nil && result.Failure == nil && meta.Kind == streamMethod && meta.Operation != commandOperation {
			return protocol.OperationResult{}, invalidRemote("stream acknowledgement arrived without an event stream")
		}
		return result, err
	}
	if mediaType != protocol.RPCStreamMediaType || meta.Kind != streamMethod {
		return protocol.OperationResult{}, invalidRemote("response content type does not match the operation")
	}
	return r.readStreamAcknowledgement(call, response, id, meta, parameters, operation, key)
}

func (r *Client) readStreamAcknowledgement(call *remoteCall, response *http.Response, id jsonrpc.ID, meta methodMeta, parameters any, operation operation, key string) (protocol.OperationResult, error) {
	body := response.Body
	// SSE's web-standard decoder repairs malformed UTF-8. Runtime JSON is exact,
	// so reject those bytes before the SSE reader can replace their meaning.
	reader := sse.NewReader(transform.NewReader(body, encoding.UTF8Validator))
	// The wire line includes the SSE field prefix. Only the assembled
	// JSON-RPC envelope counts against the message budget.
	const prefix = len("data: ")
	reader.MaxLineBytes = min(r.maxMessageBytes, math.MaxInt-prefix) + prefix
	reader.MaxEventBytes = r.maxMessageBytes
	for frame, err := range reader.Messages() {
		if err != nil {
			return protocol.OperationResult{}, call.readError(err)
		}
		if frame.ID != "" || frame.Event != rpcSSEEvent {
			return protocol.OperationResult{}, invalidRemote("stream acknowledgement has invalid sse metadata")
		}
		result, err := decodeRemoteResponse(frame.Data, id, meta, parameters, key, response.Header.Get(headerScope))
		if err != nil || result.Failure != nil {
			return result, err
		}
		result.Events = remoteEvents(call, body, reader, meta.Event, operation, parameters, result.Value)
		return result, nil
	}
	return protocol.OperationResult{}, call.readError(io.ErrUnexpectedEOF)
}

func setOptionalHeader(headers http.Header, name, value string) {
	if value != "" {
		headers.Set(name, value)
	}
}

func encodeRemoteRequest(id jsonrpc.ID, name string, parameters any, metadata protocol.CallMetadata) ([]byte, error) {
	encoded, err := protocol.JoinRequest(parameters, metadata.RequestMeta, metadata.IdempotencyKey)
	if err != nil {
		return nil, err
	}
	return jsonrpc.EncodeMessage(&jsonrpc.Request{ID: id, Method: name, Params: encoded})
}

func decodeRemoteResponse(encoded []byte, id jsonrpc.ID, method methodMeta, parameters any, key, scope string) (protocol.OperationResult, error) {
	message, err := protocol.DecodeRPCMessage(encoded)
	if err != nil {
		return protocol.OperationResult{}, invalidRemote("invalid json-rpc response")
	}
	response, ok := message.(*jsonrpc.Response)
	if !ok || response.ID.Raw() != id.Raw() {
		return protocol.OperationResult{}, invalidRemote("response does not acknowledge this request")
	}
	if response.Error != nil {
		rpcError, ok := errors.AsType[*jsonrpc.Error](response.Error)
		if !ok {
			return protocol.OperationResult{}, invalidRemote("invalid operation error envelope")
		}
		failure, err := protocol.DecodeRPCFailure(rpcError.Data)
		if err != nil {
			return protocol.OperationResult{}, invalidRemote("invalid operation problem")
		}
		problemType := failure.Problem().Type
		code, known := protocol.ProblemCode(problemType)
		if !known || int64(code) != rpcError.Code || rpcError.Message != problemType {
			return protocol.OperationResult{}, invalidRemote("operation problem does not match its envelope")
		}
		return protocol.OperationResult{Failure: failure}, nil
	}
	var receipt *protocol.Receipt
	if key != "" && method.ReturnsDecision {
		decision, err := decodeRemote[protocol.CommandDecision](response.Result)
		if err != nil {
			return protocol.OperationResult{}, err
		}
		receipt = &decision.Receipt
		if receipt.Method != method.Name || receipt.Key != key || receipt.Scope != scope || receipt.RequestID == "" {
			return protocol.OperationResult{}, invalidRemote("command decision has a different identity")
		}
		if request, ok := parameters.(protocol.CallPluginRequest); ok {
			route, source := request.Route, receipt.Source
			if source == nil || source.InstallationID != route.InstallationID || source.Release != route.Digest ||
				source.ContributionID != route.Contribution || receipt.Operation != route.Method || source.Contract == "" || source.ContractDigest == "" {
				return protocol.OperationResult{}, invalidRemote("command receipt does not match its provider")
			}
			if decision.State == "failed" {
				failure := decision.Failure
				if len(decision.Value) != 0 || failure == nil || failure.Code != protocol.PluginRefused || failure.Recovery != "review" ||
					failure.Plugin.Source != *source || failure.Plugin.Operation != receipt.Operation ||
					failure.Plugin.Code == "" || failure.Plugin.Message == "" {
					return protocol.OperationResult{}, invalidRemote("invalid plugin command refusal")
				}
				return protocol.OperationResult{Receipt: receipt, Value: &protocol.CallPluginResponse{Failure: &failure.Plugin.PluginCallFailure}}, nil
			}
		}
		if decision.State != "done" || decision.Failure != nil || len(decision.Value) == 0 {
			return protocol.OperationResult{}, invalidRemote("invalid command outcome")
		}
		response.Result = decision.Value
	}
	value, err := method.decodeResult(response.Result)
	if err != nil {
		return protocol.OperationResult{}, invalidRemote("response violates the runtime contract")
	}
	if start, ok := value.(*protocol.WatchStart); ok {
		watch := parameters.(protocol.WatchSessionRequest)
		snapshot := start.Kind == protocol.WatchSnapshot && start.After == "" && start.View != nil &&
			start.View.Info.ID == watch.SessionID && start.View.Cursor != ""
		replay := start.Kind == protocol.WatchReplay && start.After != "" && start.After == watch.After && start.View == nil
		if !snapshot && !replay {
			return protocol.OperationResult{}, invalidRemote("session watch did not acknowledge the requested position")
		}
	}
	if reply, ok := value.(*protocol.CallPluginResponse); ok && receipt != nil && reply.Failure != nil {
		return protocol.OperationResult{}, invalidRemote("successful plugin command carried a refusal")
	}
	if check := method.AcknowledgementMismatch; check != nil {
		if field := check(parameters, value); field != "" {
			return protocol.OperationResult{}, invalidRemote(fmt.Sprintf("%s acknowledgement field %q does not match its request", method.Name, field))
		}
	}
	return protocol.OperationResult{Value: value, Receipt: receipt}, nil
}

func decodeRemoteValue(encoded []byte, valueType reflect.Type) (any, error) {
	value := reflect.New(valueType)
	if err := protocol.DecodeResponse(encoded, value.Interface()); err != nil {
		return nil, invalidRemote("invalid typed response")
	}
	return value.Elem().Interface(), nil
}

func decodeRemote[T any](encoded []byte) (T, error) {
	var value T
	if err := protocol.DecodeResponse(encoded, &value); err != nil {
		return value, invalidRemote("invalid typed response")
	}
	return value, nil
}

func readRemoteMessage(reader io.Reader, limit int) ([]byte, error) {
	if limit > 0 && limit < math.MaxInt {
		reader = io.LimitReader(reader, int64(limit)+1)
	}
	encoded, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	if limit > 0 && len(encoded) > limit {
		return nil, invalidRemote("response exceeds the message limit")
	}
	return encoded, nil
}

func decodeTransportError(response *http.Response, mediaType string, limit int) error {
	failure := &TransportError{StatusCode: response.StatusCode, RequestID: response.Header.Get(headerRequestID)}
	if mediaType != protocol.HTTPProblemMediaType {
		return failure
	}
	encoded, err := readRemoteMessage(response.Body, limit)
	if err != nil {
		return errors.Join(failure, err)
	}
	var problem protocol.HTTPProblem
	if err := protocol.DecodeResponse(encoded, &problem); err == nil && problem.Status == response.StatusCode {
		failure.Type = problem.Type
	}
	return failure
}

func knownTransportRefusal(err error) bool {
	problem, ok := errors.AsType[*TransportError](err)
	if !ok {
		return false
	}
	return refusalProblems[problem.Type] == problem.StatusCode
}

func invalidRemote(detail string) error {
	return fmt.Errorf("runtime: %s: %w", detail, protocol.ErrInvalidResponse)
}

func (r *Client) authorize(request *http.Request, scope string) error {
	request.Header.Set(headerRevision, protocol.Version)
	if r.token != "" {
		request.Header.Set(headerAuthorization, "Bearer "+r.token)
	}
	if bound := r.scope.Load(); bound != nil {
		if scope != "" && scope != *bound {
			return protocol.NewFailure(protocol.ErrIdempotencyStoreMismatch, "command belongs to a different runtime scope")
		}
		scope = *bound
	}
	setOptionalHeader(request.Header, headerScope, scope)
	for name, values := range request.Header {
		for _, value := range values {
			if err := validateHeaderValue(name, value); err != nil {
				return protocol.InvalidParameters(err)
			}
		}
	}
	return nil
}

func (r *Client) confirmResponse(request *http.Request, response *http.Response) (string, error) {
	confirmed := response.Header.Get(headerScope)
	if confirmed == "" || response.Header.Get(headerRevision) != protocol.Version || (request.Header.Get(headerScope) != "" && request.Header.Get(headerScope) != confirmed) {
		return "", invalidRemote("response does not confirm revision and scope")
	}
	return confirmed, nil
}
