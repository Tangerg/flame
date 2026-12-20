package http

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/delivery/dispatch"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/go-sdk/jsonrpc"
)

type rpcHandler struct {
	router *dispatch.Router
	store  string
}

func NewRPCHandler(endpoint *delivery.Endpoint) (http.Handler, error) {
	router, err := dispatch.New(endpoint)
	if err != nil {
		return nil, err
	}
	return &rpcHandler{router: router, store: endpoint.StoreNamespace()}, nil
}

func acceptHeaders(w http.ResponseWriter, r *http.Request, store string, allowDiscovery bool) bool {
	w.Header().Set(headerRevision, protocol.Version)
	w.Header().Set(headerCacheControl, cacheNoStore)
	for _, name := range requestHeaders() {
		values := r.Header.Values(name)
		if len(values) > 1 || (len(values) == 1 && values[0] == "") {
			writeProblem(w, problemInvalidRequest, name+" must have one nonempty value")
			return false
		}
	}
	if r.Header.Get(headerRevision) != protocol.Version {
		writeProblem(w, problemRevisionMismatch, "unsupported or missing Flame-Revision")
		return false
	}
	scope := r.Header.Get(headerScope)
	if scope != store && (scope != "" || !allowDiscovery) {
		writeProblem(w, problemScopeMismatch, "the endpoint no longer identifies this store")
		return false
	}
	if r.Header.Get("Content-Encoding") != "" {
		writeProblem(w, problemUnsupportedMediaType, "content encoding is not supported")
		return false
	}
	w.Header().Set(headerScope, store)
	return true
}

func (s *rpcHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !acceptHeaders(w, r, s.store, true) {
		return
	}
	scope := r.Header.Get(headerScope)
	if r.Header.Get(headerIdempotencyKey) != "" {
		writeProblem(w, problemInvalidRequest, "RPC command identity belongs in params._command")
		return
	}
	if !isJSONMediaType(r.Header.Get(headerContentType)) {
		writeProblem(w, problemUnsupportedMediaType, "unencoded application/json is required")
		return
	}
	lifetime, cancel := context.WithCancel(r.Context())
	defer cancel()
	r = r.WithContext(lifetime)
	hint := r.Header.Get(headerMethod)
	body, err := readRPCBody(r, hint)
	if errors.Is(err, errRPCBodyTooLarge) {
		writeProblem(w, problemRequestTooLarge, err.Error())
		return
	}
	if err != nil {
		recordError(r.Context(), "rpc.read-request", err)
		writeProblem(w, problemInvalidRequest, "request body could not be read")
		return
	}

	message, err := protocol.DecodeRPCMessage(body)
	if err != nil {
		writeProblem(w, problemInvalidRequest, "invalid JSON-RPC message: "+err.Error())
		return
	}
	request, ok := message.(*jsonrpc.Request)
	if !ok || !request.IsCall() || request.ID.Raw() == "" || len(request.Params) == 0 {
		writeProblem(w, problemInvalidRequest, "expected a JSON-RPC call with a nonempty string id and named params")
		return
	}
	if hint != "" && hint != request.Method {
		writeProblem(w, problemInvalidRequest, "method header does not match the RPC envelope")
		return
	}
	name := delivery.Name(request.Method)
	if scope == "" && name != delivery.RuntimeDescribe {
		writeProblem(w, problemScopeMismatch, "Flame-Scope is required")
		return
	}
	if !acceptsDelivery(r.Header.Get("Accept"), delivery.Contract().Streams(name)) {
		writeProblem(w, problemDeliveryMismatch, "Accept does not match the method delivery")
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
	if err != nil {
		recordError(r.Context(), "rpc.encode-response", err,
			telemetry.RPCMethodKey.String(methodLabel),
		)
		writeProblem(w, problemResponseEncodingFailed, "the transport could not encode the RPC response")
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

func readRPCBody(r *http.Request, methodHint string) ([]byte, error) {
	limit := int64(delivery.MaxRPCBodyBytes)
	if methodHint == delivery.SessionsImport.String() {
		limit += protocol.MaximumSessionArtifactBytes
	}
	if r.ContentLength > limit {
		return nil, errRPCBodyTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge || int64(len(body)) > limit {
		return nil, errRPCBodyTooLarge
	}
	return body, err
}

type problemKind struct {
	name    string
	status  int
	refusal bool
	noStore bool
}

var (
	problemUnsupportedMediaType   = problemKind{name: "unsupported_media_type", status: http.StatusUnsupportedMediaType, refusal: true}
	problemRequestTooLarge        = problemKind{name: "request_too_large", status: http.StatusRequestEntityTooLarge, refusal: true}
	problemInvalidRequest         = problemKind{name: protocol.ProblemInvalidRequest, status: http.StatusBadRequest, refusal: true}
	problemForbiddenOrigin        = problemKind{name: "forbidden_origin", status: http.StatusForbidden, refusal: true, noStore: true}
	problemRevisionMismatch       = problemKind{name: protocol.ErrRevisionMismatch.Error(), status: http.StatusConflict, refusal: true, noStore: true}
	problemDeliveryMismatch       = problemKind{name: "delivery_mismatch", status: http.StatusNotAcceptable, refusal: true, noStore: true}
	problemScopeMismatch          = problemKind{name: protocol.ErrIdempotencyStoreMismatch.Error(), status: http.StatusConflict, refusal: true, noStore: true}
	problemUnauthorized           = problemKind{name: "unauthorized", status: http.StatusUnauthorized, refusal: true, noStore: true}
	problemResponseEncodingFailed = problemKind{name: "response_encoding_failed", status: http.StatusInternalServerError}
	problemInternalError          = problemKind{name: protocol.ProblemInternalError, status: http.StatusInternalServerError}

	problemKinds = []problemKind{
		problemInvalidContent, problemDigestMismatch, problemContentGone, problemPurpose, problemQuota, problemKeyConflict, problemRange,
		problemUnsupportedMediaType,
		problemRequestTooLarge,
		problemInvalidRequest,
		problemUnauthorized,
		problemForbiddenOrigin,
		problemRevisionMismatch, problemScopeMismatch, problemDeliveryMismatch,
		problemResponseEncodingFailed,
		problemInternalError,
	}
)

func (k problemKind) problemType() string { return protocol.HTTPProblemNamespace + k.name }

func writeProblem(w http.ResponseWriter, kind problemKind, detail string) {
	w.Header().Set(headerContentType, protocol.HTTPProblemMediaType+"; charset=utf-8")
	if kind.noStore {
		w.Header().Set(headerCacheControl, cacheNoStore)
	}
	w.WriteHeader(kind.status)
	// The status line is already on the wire, so a failed body write has no
	// remaining way to change what this response says.
	_ = json.MarshalWrite(w, protocol.HTTPProblem{
		Type:   kind.problemType(),
		Title:  http.StatusText(kind.status),
		Status: kind.status,
		Detail: detail,
	})
}

func isJSONMediaType(ct string) bool {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false
	}
	return mt == protocol.RPCDocumentMediaType
}

func RefusalProblems() map[string]int {
	values := make(map[string]int)
	for _, kind := range problemKinds {
		if kind.refusal {
			values[kind.problemType()] = kind.status
		}
	}
	return values
}
