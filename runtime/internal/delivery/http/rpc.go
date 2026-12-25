package http

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/integration/pluginbrowser"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/delivery/dispatch"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/go-sdk/jsonrpc"
)

type rpcHandler struct {
	router   *dispatch.Router
	endpoint *delivery.Endpoint
}

func NewRPCHandler(endpoint *delivery.Endpoint) (http.Handler, error) {
	router, err := dispatch.New(endpoint)
	if err != nil {
		return nil, err
	}
	return &rpcHandler{router: router, endpoint: endpoint}, nil
}

func acceptHeaders(w http.ResponseWriter, r *http.Request, endpoint *delivery.Endpoint, allowDiscovery bool) *http.Request {
	w.Header().Set(headerRevision, protocol.Version)
	w.Header().Set(headerCacheControl, cacheNoStore)
	for _, name := range requestHeaders() {
		values := r.Header.Values(name)
		if len(values) > 1 || (len(values) == 1 && values[0] == "") {
			writeProblem(w, protocol.ErrInvalidRequest, name+" must have one nonempty value")
			return nil
		}
	}
	if r.Header.Get(headerRevision) != protocol.Version {
		writeProblem(w, protocol.ErrRevisionMismatch, "unsupported or missing Flame-Revision")
		return nil
	}
	ctx, err := endpoint.BindBrowser(browserContext(r))
	if err != nil {
		writeProblem(w, protocol.ErrForbidden, "invalid browser use")
		return nil
	}
	store := endpoint.Scope(ctx)
	scope := r.Header.Get(headerScope)
	if scope != store && (scope != "" || !allowDiscovery) {
		writeProblem(w, protocol.ErrScopeMismatch, "the endpoint no longer identifies this store")
		return nil
	}
	if r.Header.Get("Content-Encoding") != "" {
		writeProblem(w, protocol.ErrUnsupportedMedia, "content encoding is not supported")
		return nil
	}
	w.Header().Set(headerScope, store)
	return r.WithContext(ctx)
}

func (s *rpcHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r = acceptHeaders(w, r, s.endpoint, true); r == nil {
		return
	}
	scope := r.Header.Get(headerScope)
	if len(r.Header.Values("Last-Event-ID")) != 0 {
		writeProblem(w, protocol.ErrInvalidRequest, "session replay requires an explicit params.after")
		return
	}
	if r.Header.Get(headerIdempotencyKey) != "" {
		writeProblem(w, protocol.ErrInvalidRequest, "RPC command identity belongs in params._command")
		return
	}
	if !isJSONMediaType(r.Header.Get(headerContentType)) {
		writeProblem(w, protocol.ErrUnsupportedMedia, "unencoded application/json is required")
		return
	}
	lifetime, cancel := context.WithCancel(r.Context())
	defer cancel()
	r = r.WithContext(lifetime)
	hint := r.Header.Get(headerMethod)
	body, err := readRPCBody(r)
	if errors.Is(err, errRPCBodyTooLarge) {
		writeProblem(w, protocol.ErrTooLarge, err.Error())
		return
	}
	if err != nil {
		recordError(r.Context(), "rpc.read-request", err)
		writeProblem(w, protocol.ErrInvalidRequest, "request body could not be read")
		return
	}

	message, err := protocol.DecodeRPCMessage(body)
	request, ok := message.(*jsonrpc.Request)
	if err != nil || !ok || !request.IsCall() || jsontext.Value(request.Params).Kind() != jsontext.KindBeginObject {
		invalidRPCRequest(w, body, err)
		return
	}
	if hint != "" && hint != request.Method {
		writeProblem(w, protocol.ErrInvalidRequest, "method header does not match the RPC envelope")
		return
	}
	name := delivery.Name(request.Method)
	if scope == "" && name != delivery.RuntimeDescribe {
		writeProblem(w, protocol.ErrScopeMismatch, "Flame-Scope is required")
		return
	}
	if !acceptsDelivery(r.Header.Get("Accept"), delivery.Contract().Streams(name)) {
		writeProblem(w, protocol.ErrDeliveryMismatch, "Accept does not match the method delivery")
		return
	}
	methodLabel := request.Method
	ctx := operation.WithRequestID(r.Context(), w.Header().Get(headerRequestID))
	reply := s.router.Call(ctx, request)
	if reply.EventStream != nil {
		serveStream(w, r, &reply.Response, reply.EventStream, methodLabel, cancel)
		return
	}

	writeRPCResponse(w, r, &reply.Response, methodLabel)
}

// The JSON-RPC library omits an invalid ID. Parse and envelope errors
// must still include an explicit null when no call can be identified.
func invalidRPCRequest(w http.ResponseWriter, body []byte, cause error) {
	var id *string
	failure := protocol.NewFailure(protocol.ErrInvalidRequest, "expected a JSON-RPC call with a string id and named params")
	if errors.Is(cause, protocol.ErrParseError) {
		failure = protocol.NewFailure(protocol.ErrParseError, "invalid JSON document")
	} else {
		var envelope struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(body, &envelope) == nil && envelope.ID != "" {
			id = &envelope.ID
		}
	}
	reply := struct {
		Version string         `json:"jsonrpc"`
		ID      *string        `json:"id"`
		Error   *jsonrpc.Error `json:"error"`
	}{"2.0", id, dispatch.Error(w.Header().Get(headerRequestID), failure)}
	w.Header().Set(headerContentType, jsonUTF8MediaType)
	w.WriteHeader(protocol.RPCCallStatus)
	if err := json.MarshalWrite(w, reply); err != nil {
		slog.Error("write RPC refusal", telemetry.Error(err))
	}
}

func acceptsDelivery(accept string, stream bool) bool {
	var document, events bool
	for value := range strings.SplitSeq(accept, ",") {
		switch strings.TrimSpace(value) {
		case protocol.RPCDocumentMediaType:
			document = true
		case protocol.RPCStreamMediaType:
			events = true
		default:
			return false
		}
	}
	return document && events == stream
}

func writeRPCResponse(w http.ResponseWriter, r *http.Request, response *jsonrpc.Response, methodLabel string) {
	responseBytes, err := jsonrpc.EncodeMessage(response)
	if err == nil && len(responseBytes) > protocol.MaximumMessageBytes {
		err = fmt.Errorf("%s answers with %d bytes, more than the limit of %d", methodLabel, len(responseBytes), protocol.MaximumMessageBytes)
	}
	if err != nil {
		writeDefect(w, r, "the response could not be sent", err)
		return
	}
	w.Header().Set(headerContentType, protocol.RPCDocumentMediaType+"; charset=utf-8")
	w.Header().Set(headerMethod, methodLabel)
	w.WriteHeader(protocol.RPCCallStatus)
	if _, err := w.Write(responseBytes); err != nil {
		recordError(r.Context(), "rpc.write-response", err,
			telemetry.RPCMethodKey.String(methodLabel),
		)
	}
}

var errRPCBodyTooLarge = errors.New("request body exceeds limit")

func readRPCBody(r *http.Request) ([]byte, error) {
	limit := int64(delivery.MaxRPCBodyBytes)
	if r.ContentLength > limit {
		return nil, errRPCBodyTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge || int64(len(body)) > limit {
		return nil, errRPCBodyTooLarge
	}
	return body, err
}

// writeDefect answers for a failure of Runtime itself. Only the log says why.
func writeDefect(w http.ResponseWriter, r *http.Request, detail string, cause error) {
	slog.ErrorContext(r.Context(), "http: request failed", telemetry.RequestID(w.Header().Get(headerRequestID)), telemetry.Error(cause))
	writeProblem(w, protocol.ErrInternal, detail)
}

func writeProblem(w http.ResponseWriter, kind error, detail string) {
	problem, status := protocol.NewHTTPProblem(w.Header().Get(headerRequestID), kind, detail)
	w.Header().Set(headerContentType, protocol.HTTPProblemMediaType+"; charset=utf-8")
	w.Header().Set(headerCacheControl, cacheNoStore)
	w.Header().Set(headerRevision, protocol.Version)
	w.WriteHeader(status)
	if err := json.MarshalWrite(w, problem); err != nil {
		slog.Error("write HTTP failure", telemetry.Error(err))
	}
}

func isJSONMediaType(ct string) bool {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false
	}
	return mt == protocol.RPCDocumentMediaType
}

func browserContext(r *http.Request) context.Context {
	credentials := pluginbrowser.Credentials{Realm: r.Header.Get(headerRealm), Use: r.Header.Get(headerUse)}
	if credentials == (pluginbrowser.Credentials{}) {
		return r.Context()
	}
	return pluginbrowser.WithCredentials(r.Context(), credentials)
}
