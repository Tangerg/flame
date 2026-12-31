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

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/go-sdk/jsonrpc"
	"github.com/Tangerg/sse"
	"golang.org/x/text/encoding"
	"golang.org/x/text/transform"
)

type TransportError struct {
	StatusCode int
	Problem    *protocol.HTTPProblem
	RequestID  string
}

func (e *TransportError) Error() string {
	return fmt.Sprintf("runtime: transport returned http %d", e.StatusCode)
}

func (e *TransportError) Unwrap() error {
	if e.Problem == nil {
		return nil
	}
	return e.Problem.Cause()
}

func (c *Client) ensureScope(ctx context.Context) error {
	if c.scope.Load() != nil {
		return nil
	}
	_, err := c.Discover(ctx)
	return err
}

func (c *Client) invokeOperation(ctx context.Context, name string, parameters any, options protocol.CommandOptions) (result protocol.OperationResult, err error) {
	meta, found := lookupMethod(name)
	if !found {
		return protocol.OperationResult{}, protocol.NewFailure(protocol.ErrMethodNotFound, "unknown runtime operation")
	}
	operation := invocationOperation(meta, options)
	if name != "runtime.describe" && (c.runtime == nil || options.IdempotencyNamespace != "") {
		if err := c.ensureScope(ctx); err != nil {
			return protocol.OperationResult{}, err
		}
	}
	if c.runtime != nil {
		if _, err := c.boundScope(options.IdempotencyNamespace); err != nil {
			return protocol.OperationResult{}, err
		}
		result, err = c.invokeFrame(ctx, meta, name, parameters, options, operation)
	} else {
		result, err = c.invokeHTTP(ctx, meta, name, parameters, options, operation)
	}
	if result.Events != nil {
		result.Events = checkedEvents(result.Value, result.Events)
	}
	if discovery, ok := result.Value.(*protocol.DiscoverResponse); ok && err == nil {
		scope := discovery.Scope
		if discovery.Revision != protocol.Version || scope == "" {
			return protocol.OperationResult{}, invalidRemote("incompatible runtime discovery")
		}
		if !c.scope.CompareAndSwap(nil, &scope) && *c.scope.Load() != scope {
			return protocol.OperationResult{}, invalidRemote("connection scope changed")
		}
	}
	return result, err
}

func (c *Client) invokeHTTP(ctx context.Context, meta methodMeta, name string, parameters any, options protocol.CommandOptions, operation operation) (result protocol.OperationResult, err error) {
	call, err := c.begin(ctx)
	if err != nil {
		return protocol.OperationResult{}, err
	}
	dispatched := false
	var body io.ReadCloser
	defer func() {
		if result.Events == nil {
			call.finish(body)
		}
		if dispatched && operation == commandOperation && result.Receipt == nil {
			err = commandDeliveryError(err)
		}
	}()
	var build string
	if name == "runtime.describe" {
		build, err = c.publicBuild(call.ctx)
		if err != nil {
			return protocol.OperationResult{}, call.readError(err)
		}
	}
	id, err := jsonrpc.MakeID(rand.Text())
	if err != nil {
		return protocol.OperationResult{}, err
	}
	request, err := c.newRPCRequest(call.ctx, id, meta, parameters, options)
	if err != nil {
		return protocol.OperationResult{}, err
	}
	if err := call.contextError(); err != nil {
		return protocol.OperationResult{}, err
	}
	dispatched = true
	response, err := c.send(request)
	if err != nil {
		return protocol.OperationResult{}, call.readError(err)
	}
	body = response.Body
	if err := call.contextError(); err != nil {
		return protocol.OperationResult{}, err
	}
	if response.StatusCode != protocol.RPCCallStatus {
		mediaType, _, _ := mime.ParseMediaType(response.Header.Get(headerContentType))
		return protocol.OperationResult{}, call.readError(decodeTransportError(response, mediaType, c.maxMessageBytes))
	}
	confirmed, err := c.confirmResponse(request, response)
	if err != nil {
		return protocol.OperationResult{}, err
	}
	result, err = c.readAcknowledgement(call, response, id, meta, parameters, options.IdempotencyKey)
	if discovery, ok := result.Value.(*protocol.DiscoverResponse); ok {
		if discovery.Scope != confirmed || discovery.Build != build {
			return protocol.OperationResult{}, invalidRemote("discovery disagrees with the HTTP connection")
		}
	}
	return result, err
}

// No credentials or client metadata may leave this connection before the
// destination has advertised the only revision this build understands.
func (c *Client) publicBuild(ctx context.Context) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint+protocol.InfoPath, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set(headerAccept, protocol.RPCDocumentMediaType)
	response, err := c.send(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	mediaType, _, _ := mime.ParseMediaType(response.Header.Get(headerContentType))
	if response.StatusCode != http.StatusOK {
		return "", decodeTransportError(response, mediaType, c.maxMessageBytes)
	}
	if mediaType != protocol.RPCDocumentMediaType {
		return "", invalidRemote("expected runtime info as json")
	}
	raw, err := readRemoteMessage(response.Body, c.maxMessageBytes)
	if err != nil {
		return "", err
	}
	info, err := decodeRemote[protocol.RuntimeInfo](raw)
	if err != nil {
		return "", err
	}
	if info.Product != "flame" || info.Revision != protocol.Version {
		return "", protocol.ErrRevisionMismatch
	}
	return info.Build, nil
}

func (c *Client) newRPCRequest(ctx context.Context, id jsonrpc.ID, meta methodMeta, parameters any, options protocol.CommandOptions) (*http.Request, error) {
	name := meta.Name
	body, err := protocol.EncodeRPCRequest(id, name, parameters, options)
	if err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+rpcPath, bytes.NewReader(body))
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
	if err := c.authorize(request, options.IdempotencyNamespace); err != nil {
		return nil, err
	}
	return request, nil
}

func (c *Client) readAcknowledgement(call *remoteCall, response *http.Response, id jsonrpc.ID, meta methodMeta, parameters any, key string) (protocol.OperationResult, error) {
	mediaType, _, err := mime.ParseMediaType(response.Header.Get(headerContentType))
	if err != nil {
		return protocol.OperationResult{}, invalidRemote("response content type is invalid")
	}
	if mediaType == protocol.RPCDocumentMediaType {
		encoded, err := readRemoteMessage(response.Body, c.maxMessageBytes)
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
	return c.readStreamAcknowledgement(call, response, id, meta, parameters, key)
}

func (c *Client) readStreamAcknowledgement(call *remoteCall, response *http.Response, id jsonrpc.ID, meta methodMeta, parameters any, key string) (protocol.OperationResult, error) {
	body := response.Body
	// SSE's web-standard decoder repairs malformed UTF-8. Runtime JSON is exact,
	// so reject those bytes before the SSE reader can replace their meaning.
	reader := sse.NewReader(transform.NewReader(body, encoding.UTF8Validator))
	// The wire line includes the SSE field prefix. Only the assembled
	// JSON-RPC envelope counts against the message budget.
	const prefix = len("data: ")
	reader.MaxLineBytes = min(c.maxMessageBytes, math.MaxInt-prefix) + prefix
	reader.MaxEventBytes = c.maxMessageBytes
	for frame, err := range reader.Messages() {
		if err != nil {
			return protocol.OperationResult{}, call.readError(err)
		}
		if frame.IDSet || frame.ID != "" || frame.Event != rpcSSEEvent {
			return protocol.OperationResult{}, invalidRemote("stream acknowledgement has invalid sse metadata")
		}
		result, err := decodeRemoteResponse(frame.Data, id, meta, parameters, key, response.Header.Get(headerScope))
		if err != nil || result.Failure != nil {
			return result, err
		}
		result.Events = remoteEvents(call, body, reader, response.Header.Get(headerRequestID), meta)
		return result, nil
	}
	return protocol.OperationResult{}, call.readError(io.ErrUnexpectedEOF)
}

func setOptionalHeader(headers http.Header, name, value string) {
	if value != "" {
		headers.Set(name, value)
	}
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
		problemType := failure.Problem().Code
		code, known := protocol.ProblemCode(problemType)
		if !known || int64(code) != rpcError.Code || rpcError.Message == "" {
			return protocol.OperationResult{}, invalidRemote("operation problem does not match its envelope")
		}
		if key != "" && failure.Problem().Recorded == nil {
			return protocol.OperationResult{}, fmt.Errorf("%w: %w", ErrAcknowledgementUnknown, failure)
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
		var binding *protocol.InvocationTarget
		if request, ok := parameters.(protocol.CallPluginRequest); ok {
			binding = &request.InvocationTarget
		}
		if !receipt.Matches(scope, method.Name, key, binding) {
			return protocol.OperationResult{}, invalidRemote("command decision has a different identity")
		}
		if request, ok := parameters.(protocol.CallPluginRequest); ok {
			output, err := decision.PluginOutput(request.InvocationTarget)
			if errors.Is(err, protocol.ErrInvalidResponse) {
				return protocol.OperationResult{}, invalidRemote("invalid plugin command decision")
			}
			return protocol.OperationResult{Value: output, Receipt: receipt}, err
		}
		value, err := decision.ResultValue()
		if errors.Is(err, protocol.ErrInvalidResponse) {
			return protocol.OperationResult{}, invalidRemote("invalid command outcome")
		}
		if err != nil {
			return protocol.OperationResult{Receipt: receipt}, err
		}
		response.Result = value
	}
	value, err := method.decodeResult(response.Result, parameters)
	if err != nil {
		return protocol.OperationResult{}, err
	}
	if start, ok := value.(*protocol.PluginStart); ok {
		request := parameters.(protocol.CallPluginRequest)
		acknowledged := start.Receipt == nil
		if key != "" {
			acknowledged = start.Receipt != nil && start.Receipt.Matches(scope, method.Name, key, &request.InvocationTarget)
		}
		if start.InvocationTarget != request.InvocationTarget || !acknowledged {
			return protocol.OperationResult{}, invalidRemote("plugin stream acknowledged another invocation")
		}
	}
	return protocol.OperationResult{Value: value, Receipt: receipt}, nil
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
	if err := protocol.DecodeResponse(encoded, &problem); err == nil && problem.Matches(response.StatusCode, failure.RequestID) {
		failure.Problem = &problem
	}
	return failure
}

func httpRegistration(err error) *bool {
	problem, ok := errors.AsType[*TransportError](err)
	if !ok || problem.Problem == nil {
		return nil
	}
	return problem.Problem.Failure.Recorded
}

// Dispatched reports whether the Runtime may have taken on the command of a
// failed attempt. It says nothing about other attempts under the same key.
func Dispatched(err error) bool {
	_, decided := errors.AsType[*protocol.CommandError](err)
	failure, refused := errors.AsType[protocol.Failure](err)
	return decided || refused && failure.Recorded() || errors.Is(err, ErrAcknowledgementUnknown)
}

func commandDeliveryError(err error) error {
	if err == nil || httpRegistration(err) != nil || errors.Is(err, ErrAcknowledgementUnknown) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrAcknowledgementUnknown, err)
}

func invalidRemote(detail string) error {
	return fmt.Errorf("%w: %s", protocol.ErrInvalidResponse, detail)
}

func (c *Client) boundScope(scope string) (string, error) {
	if bound := c.scope.Load(); bound != nil {
		if scope != "" && scope != *bound {
			return "", protocol.NewFailure(protocol.ErrScopeMismatch, "command belongs to a different runtime scope")
		}
		scope = *bound
	}
	return scope, nil
}

func (c *Client) authorize(request *http.Request, scope string) error {
	request.Header.Set(headerRevision, protocol.Version)
	if c.token != "" {
		request.Header.Set(headerAuthorization, "Bearer "+c.token)
	}
	scope, err := c.boundScope(scope)
	if err != nil {
		return err
	}
	setOptionalHeader(request.Header, headerScope, scope)
	if principal, ok := request.Context().Value(browserKey{}).(browserPrincipal); ok {
		if principal.client != c || scope == "" {
			return protocol.ErrForbidden
		}
		setOptionalHeader(request.Header, headerRealmCredential, principal.credential)
		setOptionalHeader(request.Header, headerUse, principal.use)
	}
	for name, values := range request.Header {
		for _, value := range values {
			if err := validateHeaderValue(name, value); err != nil {
				return protocol.InvalidParameters(err)
			}
		}
	}
	return nil
}

func (c *Client) confirmResponse(request *http.Request, response *http.Response) (string, error) {
	requested, confirmed := request.Header.Get(headerScope), response.Header.Get(headerScope)
	differs := requested != "" && requested != confirmed
	if confirmed == "" || differs || response.Header.Get(headerRevision) != protocol.Version {
		return "", invalidRemote("response does not confirm revision and scope")
	}
	return confirmed, nil
}

type browserKey struct{}
type browserPrincipal struct {
	client          *Client
	credential, use string
}

// BrowserContext confines an original Realm credential to the connection
// that opened it. A control call has no use. During module preparation
// the trusted loader supplies "plan." followed by the planned execution's ID.
func (c *Client) BrowserContext(ctx context.Context, credential, use string) (context.Context, error) {
	if c.runtime != nil || c.scope.Load() == nil || credential == "" {
		return nil, protocol.ErrForbidden
	}
	if err := validateHeaderValue(headerRealmCredential, credential); err != nil {
		return nil, err
	}
	if err := validateHeaderValue(headerUse, use); err != nil {
		return nil, err
	}
	return context.WithValue(ctx, browserKey{}, browserPrincipal{client: c, credential: credential, use: use}), nil
}
