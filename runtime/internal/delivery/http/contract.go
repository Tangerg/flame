package http

import (
	"net/http"
	"reflect"
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/go-chi/chi/v5"
)

// A header read by a handler but missing from the CORS allowlist fails a browser
// preflight before the handler can report anything.
const (
	headerAuthorization  = "Authorization"
	headerContentType    = "Content-Type"
	headerIdempotencyKey = "Idempotency-Key"
	headerRealm          = "Flame-Realm-Credential"
	headerUse            = "Flame-Use"
	headerScope          = "Flame-Scope"
	headerRequestID      = "X-Request-Id"
	headerMethod         = "X-Method"
	headerRevision       = "Flame-Revision"
	headerFilename       = "Flame-Filename"
	headerPurpose        = "Flame-Purpose"
	headerSHA256         = "Flame-SHA256"
)

const (
	headerCacheControl = "Cache-Control"
	jsonUTF8MediaType  = "application/json; charset=utf-8"
	bearerScheme       = "Bearer"
	cacheNoStore       = "no-store"
	cacheEventStream   = "no-cache, no-store, must-revalidate"
)

// Selecting the first repeated value would let transport order choose command
// authority.
func requestHeaders() []string {
	return []string{
		headerAuthorization,
		"Accept",
		headerContentType,
		headerIdempotencyKey,
		headerScope, headerRealm, headerUse,
		headerMethod,
		headerRevision,
		headerFilename, headerPurpose, headerSHA256,
		"Range", "If-Range", "If-None-Match", "Content-Encoding",
	}
}

type EndpointKind string

const (
	EndpointKindRPC     EndpointKind = "rpc"
	EndpointKindSidecar EndpointKind = "sidecar"
	EndpointKindContent EndpointKind = "content"
	endpointKindStreams EndpointKind = "streams"
	endpointKindControl EndpointKind = "pluginControl"
)

type EndpointAuthentication string

const (
	EndpointAuthenticationNone       EndpointAuthentication = "none"
	EndpointAuthenticationLocalToken EndpointAuthentication = "localToken"
	EndpointAuthenticationRealm      EndpointAuthentication = "pluginRealm"
	// The upgrade carries no credential. Every stream on it presents its own.
	EndpointAuthenticationStream EndpointAuthentication = "perStream"
)

const (
	endpointRPC       = "rpc"
	endpointInfo      = "info"
	endpointLiveness  = "liveness"
	endpointReadiness = "readiness"
)

const (
	PluginControlPath = "/frame"
	rpcPath           = "/rpc"
)

type EndpointSpec struct {
	Name           string
	Kind           EndpointKind
	Method         string
	Path           string
	Authentication EndpointAuthentication
	// These statuses carry the endpoint response. Problem envelopes belong
	// to the serving protocol, including Frame for the control endpoint.
	ResponseStatuses []int
	ResponseType     reflect.Type
}

type endpointRegistration struct {
	EndpointSpec
	handler func(*Server, http.ResponseWriter, *http.Request)
}

type EnumSpec struct {
	Type   reflect.Type
	Values []string
}

type HeaderSpec struct {
	Authorization                                   string
	ContentType                                     string
	IdempotencyKey                                  string
	Scope                                           string
	RequestID                                       string
	Method                                          string
	Revision                                        string
	Purpose, Filename, SHA256, RealmCredential, Use string
}

type ContractSpec struct {
	Headers   HeaderSpec
	Endpoints []EndpointSpec
	Enums     []EnumSpec
}

var endpointRegistry = struct {
	Endpoints []endpointRegistration
	Enums     []EnumSpec
}{
	Endpoints: []endpointRegistration{
		{
			EndpointSpec: EndpointSpec{Name: "stageContent", Kind: EndpointKindContent, Method: http.MethodPost, Path: "/content", Authentication: EndpointAuthenticationLocalToken, ResponseStatuses: []int{http.StatusCreated, http.StatusOK}, ResponseType: reflect.TypeFor[protocol.ContentDecision]()},
			handler:      (*Server).stageContent,
		},
		{
			EndpointSpec: EndpointSpec{Name: "readContent", Kind: EndpointKindContent, Method: http.MethodGet, Path: "/content/{ref}", Authentication: EndpointAuthenticationLocalToken, ResponseStatuses: []int{http.StatusOK, http.StatusPartialContent, http.StatusNotModified}},
			handler:      (*Server).readContent,
		},
		{
			EndpointSpec: EndpointSpec{Name: "pluginControl", Kind: endpointKindControl, Method: http.MethodPost, Path: PluginControlPath, Authentication: EndpointAuthenticationRealm, ResponseStatuses: []int{http.StatusOK}},
			handler: func(server *Server, w http.ResponseWriter, r *http.Request) {
				server.pluginControl.ServeHTTP(w, r)
			},
		},
		{
			EndpointSpec: EndpointSpec{
				Name:             endpointRPC,
				Kind:             EndpointKindRPC,
				Method:           http.MethodPost,
				Path:             rpcPath,
				Authentication:   EndpointAuthenticationLocalToken,
				ResponseStatuses: []int{protocol.RPCCallStatus},
			},
			handler: func(server *Server, w http.ResponseWriter, r *http.Request) { server.rpc.ServeHTTP(w, r) },
		},
		{
			EndpointSpec: EndpointSpec{Name: "streams", Kind: endpointKindStreams, Method: http.MethodGet, Path: rpcPath + "/streams", Authentication: EndpointAuthenticationStream, ResponseStatuses: []int{http.StatusSwitchingProtocols}},
			handler:      (*Server).serveStreamSocket,
		},
		{
			EndpointSpec: EndpointSpec{
				Name:             endpointInfo,
				Kind:             EndpointKindSidecar,
				Method:           http.MethodGet,
				Path:             protocol.InfoPath,
				Authentication:   EndpointAuthenticationNone,
				ResponseStatuses: []int{http.StatusOK},
				ResponseType:     reflect.TypeFor[protocol.RuntimeInfo](),
			},
			handler: (*Server).handleInfo,
		},
		{
			EndpointSpec: EndpointSpec{
				Name:             endpointLiveness,
				Kind:             EndpointKindSidecar,
				Method:           http.MethodGet,
				Path:             "/health/live",
				Authentication:   EndpointAuthenticationNone,
				ResponseStatuses: []int{http.StatusOK},
				ResponseType:     reflect.TypeFor[LivenessStatus](),
			},
			handler: (*Server).handleLiveness,
		},
		{
			EndpointSpec: EndpointSpec{
				Name:             endpointReadiness,
				Kind:             EndpointKindSidecar,
				Method:           http.MethodGet,
				Path:             "/health/ready",
				Authentication:   EndpointAuthenticationNone,
				ResponseStatuses: []int{http.StatusOK, http.StatusServiceUnavailable},
				ResponseType:     reflect.TypeFor[ReadinessStatus](),
			},
			handler: (*Server).handleReadiness,
		},
	},
	Enums: []EnumSpec{
		{Type: reflect.TypeFor[ReadinessState](), Values: []string{string(starting), string(ready), string(draining), string(blocked)}},
	},
}

func Contract() ContractSpec {
	contract := ContractSpec{
		Headers: HeaderSpec{
			Authorization: headerAuthorization, ContentType: headerContentType,
			IdempotencyKey: headerIdempotencyKey, Scope: headerScope,
			RequestID: headerRequestID,
			Method:    headerMethod, Revision: headerRevision,
			RealmCredential: headerRealm, Use: headerUse, Purpose: headerPurpose, Filename: headerFilename, SHA256: headerSHA256,
		},
		Endpoints: make([]EndpointSpec, len(endpointRegistry.Endpoints)),
		Enums:     make([]EnumSpec, len(endpointRegistry.Enums)),
	}
	for index, registration := range endpointRegistry.Endpoints {
		endpoint := registration.EndpointSpec
		endpoint.ResponseStatuses = slices.Clone(endpoint.ResponseStatuses)
		contract.Endpoints[index] = endpoint
	}
	for index, enum := range endpointRegistry.Enums {
		enum.Values = slices.Clone(enum.Values)
		contract.Enums[index] = enum
	}
	return contract
}

func registerEndpoints(router *chi.Mux, server *Server) {
	for _, endpoint := range endpointRegistry.Endpoints {
		handler := endpoint.handler
		var routed http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.RawQuery != "" || r.URL.ForceQuery || r.URL.RawPath != "" || (r.Method == http.MethodGet && r.ContentLength != 0) {
				writeProblem(w, protocol.ErrInvalidRequest, "unexpected query, encoded path or body")
				return
			}
			handler(server, w, r)
		})
		switch endpoint.Authentication {
		case EndpointAuthenticationLocalToken:
			routed = server.protectRuntime(routed)
		case EndpointAuthenticationRealm:
			control := routed
			routed = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if server.grant != nil || !server.trustedRequest(r) {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				control.ServeHTTP(w, r)
			})
		case EndpointAuthenticationStream:
			socket := routed
			routed = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !server.trustedRequest(r) {
					writeProblem(w, protocol.ErrForbidden, "request authority is not trusted by this server")
					return
				}
				socket.ServeHTTP(w, r)
			})
		case EndpointAuthenticationNone:
		default:
			panic("http: endpoint has invalid authentication policy")
		}
		router.Method(endpoint.Method, endpoint.Path, routed)
	}
}
