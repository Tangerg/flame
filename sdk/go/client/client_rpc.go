package client

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"reflect"

	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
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

func (r *Client) invokeOperation(ctx context.Context, name string, parameters any, options protocol.CallMetadata) (result protocol.OperationResult, err error) {
	meta, found := lookupMethod(name)
	if !found {
		return protocol.OperationResult{}, protocol.NewFailure(protocol.ErrMethodNotFound, "unknown runtime operation")
	}
	operation, err := invocationOperation(meta, parameters)
	if err != nil {
		return protocol.OperationResult{}, err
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
	id, err := jsonrpc.MakeID(rand.Text())
	if err != nil {
		return protocol.OperationResult{}, err
	}
	request, err := r.newRPCRequest(call.ctx, id, name, parameters, options)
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
	return r.readAcknowledgement(call, response, id, meta, parameters, operation)
}

func (r *Client) newRPCRequest(ctx context.Context, id jsonrpc.ID, name string, parameters any, options protocol.CallMetadata) (*http.Request, error) {
	body, err := encodeRemoteRequest(id, name, parameters, options.RequestMeta)
	if err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	// A response lost after dispatch is an unknown acknowledgement. Recovery
	// belongs to the caller's retained command identity, never net/http replay.
	request.GetBody = nil
	request.Header.Set(headerMethod, name)
	request.Header.Set(headerContentType, protocol.RPCDocumentMediaType)
	request.Header.Set(headerAccept, protocol.RPCDocumentMediaType+", "+protocol.RPCStreamMediaType)
	if r.callbackCall != "" {
		request.Header.Set(headerAuthorization, r.token)
		request.Header.Set(pluginmcp.CallHeader, r.callbackCall)
		if invocation, invocationErr := pluginmcp.InvocationFromContext(ctx); invocationErr == nil {
			value, encodeErr := json.Marshal(invocation)
			if encodeErr != nil {
				return nil, encodeErr
			}
			request.Header.Set(pluginmcp.InvocationHeader, string(value))
		}
	} else if r.token != "" {
		request.Header.Set(headerAuthorization, "Bearer "+r.token)
	}
	if key := options.IdempotencyKey; key != "" {
		if err := protocol.ValidateIdempotencyKey(key); err != nil {
			return nil, protocol.InvalidParameters(err)
		}
		request.Header.Set(headerIdempotencyKey, key)
	}
	setOptionalHeader(request.Header, headerIdempotencyNamespace, options.IdempotencyNamespace)
	setOptionalHeader(request.Header, headerLastEventID, options.AfterEventID)
	for name, values := range request.Header {
		for _, value := range values {
			if err := validateHeaderValue(name, value); err != nil {
				return nil, protocol.InvalidParameters(err)
			}
		}
	}
	return request, nil
}

func (r *Client) readAcknowledgement(call *remoteCall, response *http.Response, id jsonrpc.ID, meta methodMeta, parameters any, operation operation) (protocol.OperationResult, error) {
	mediaType, _, err := mime.ParseMediaType(response.Header.Get(headerContentType))
	if response.StatusCode != protocol.RPCCallStatus {
		if r.callbackCall != "" && response.StatusCode == http.StatusGone {
			return protocol.OperationResult{}, pluginmcp.ErrStaleCall
		}
		return protocol.OperationResult{}, call.readError(decodeTransportError(response, mediaType, r.maxMessageBytes))
	}
	if err != nil {
		return protocol.OperationResult{}, invalidRemote("response content type is invalid")
	}
	if mediaType == protocol.RPCDocumentMediaType {
		encoded, err := readRemoteMessage(response.Body, r.maxMessageBytes)
		if err != nil {
			return protocol.OperationResult{}, call.readError(err)
		}
		result, err := decodeRemoteResponse(encoded, id, meta, parameters)
		if err == nil && result.Failure == nil && meta.Kind == streamMethod && meta.Operation != commandOperation {
			return protocol.OperationResult{}, invalidRemote("stream acknowledgement arrived without an event stream")
		}
		return result, err
	}
	if mediaType != protocol.RPCStreamMediaType || meta.Kind != streamMethod {
		return protocol.OperationResult{}, invalidRemote("response content type does not match the operation")
	}
	return r.readStreamAcknowledgement(call, response.Body, id, meta, parameters, operation)
}

func (r *Client) readStreamAcknowledgement(call *remoteCall, body io.ReadCloser, id jsonrpc.ID, meta methodMeta, parameters any, operation operation) (protocol.OperationResult, error) {
	// SSE's web-standard decoder repairs malformed UTF-8. Runtime JSON is exact,
	// so reject those bytes before the SSE reader can replace their meaning.
	reader := sse.NewReader(transform.NewReader(body, encoding.UTF8Validator))
	reader.MaxLineBytes = r.maxMessageBytes
	reader.MaxEventBytes = r.maxMessageBytes
	for frame, err := range reader.Messages() {
		if err != nil {
			return protocol.OperationResult{}, call.readError(err)
		}
		if frame.ID != "" || frame.Event != defaultSSEEvent {
			return protocol.OperationResult{}, invalidRemote("stream acknowledgement has invalid sse metadata")
		}
		result, err := decodeRemoteResponse(frame.Data, id, meta, parameters)
		if err != nil || result.Failure != nil {
			return result, err
		}
		result.Events = remoteEvents(call, body, reader, meta.Event, operation, result.Value)
		return result, nil
	}
	return protocol.OperationResult{}, call.readError(io.ErrUnexpectedEOF)
}

func setOptionalHeader(headers http.Header, name, value string) {
	if value != "" {
		headers.Set(name, value)
	}
}

func encodeRemoteRequest(id jsonrpc.ID, name string, parameters any, metadata protocol.RequestMeta) ([]byte, error) {
	encoded, err := json.Marshal(parameters)
	if err != nil {
		return nil, err
	}
	var object map[string]jsontext.Value
	if err := json.Unmarshal(encoded, &object); err != nil {
		return nil, err
	}
	meta, err := json.Marshal(metadata)
	if err != nil {
		return nil, err
	}
	object[protocol.RequestMetaMember] = meta
	encoded, err = json.Marshal(object, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	return jsonrpc.EncodeMessage(&jsonrpc.Request{ID: id, Method: name, Params: encoded})
}

func decodeRemoteResponse(encoded []byte, id jsonrpc.ID, method methodMeta, parameters any) (protocol.OperationResult, error) {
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
		code, known := problemCodes[problemType]
		if !known || int64(code) != rpcError.Code || rpcError.Message != problemType {
			return protocol.OperationResult{}, invalidRemote("operation problem does not match its envelope")
		}
		return protocol.OperationResult{Failure: failure}, nil
	}
	value, err := method.decodeResult(response.Result)
	if err != nil {
		return protocol.OperationResult{}, invalidRemote("response violates the runtime contract")
	}
	if check := method.AcknowledgementMismatch; check != nil {
		if field := check(parameters, value); field != "" {
			return protocol.OperationResult{}, invalidRemote(fmt.Sprintf("%s acknowledgement field %q does not match its request", method.Name, field))
		}
	}
	return protocol.OperationResult{Value: value}, nil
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
	if errors.Is(err, pluginmcp.ErrStaleCall) {
		return true
	}
	problem, ok := errors.AsType[*TransportError](err)
	if !ok {
		return false
	}
	return refusalProblems[problem.Type] == problem.StatusCode
}

func invalidRemote(detail string) error {
	return fmt.Errorf("runtime: %s: %w", detail, protocol.ErrInvalidResponse)
}
