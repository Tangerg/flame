package http

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/go-chi/chi/v5"
)

const serverReadHeaderTimeout = 10 * time.Second

type Server struct {
	info protocol.RuntimeInfo

	authentication Authentication
	corsOrigins    []string
	healthProbes   []*healthProbeRunner

	endpoint      *delivery.Endpoint
	rpc           http.Handler
	pluginControl http.Handler
	web           http.Handler

	httpServer   *http.Server
	handlerCtx   context.Context
	stopHandlers context.CancelFunc
	unstarted    unstartedConnections
}

type Config struct {
	Endpoint *delivery.Endpoint

	PluginControl http.Handler

	Addr string

	ServerInfo protocol.ServerInfo

	Authentication Authentication

	CORSOrigins []string

	WebApplication http.Handler

	HealthProbes []HealthProbe
}

func NewServer(cfg Config) (*Server, error) {
	if cfg.Endpoint == nil || cfg.PluginControl == nil {
		return nil, errors.New("http: Endpoint and PluginControl are required")
	}
	if cfg.Addr == "" {
		return nil, errors.New("http: Addr is required")
	}
	if err := cfg.Authentication.validateListener(cfg.Addr); err != nil {
		return nil, err
	}
	if err := delivery.ValidateInstanceID(cfg.ServerInfo.InstanceID); err != nil {
		return nil, fmt.Errorf("http: ServerInfo.InstanceID: %w", err)
	}
	seenProbes := make(map[string]struct{}, len(cfg.HealthProbes))
	for _, probe := range cfg.HealthProbes {
		if probe.Name == "" {
			return nil, errors.New("http: health probe name is required")
		}
		if probe.Probe == nil {
			return nil, errors.New("http: health probe " + probe.Name + " has no function")
		}
		if _, exists := seenProbes[probe.Name]; exists {
			return nil, errors.New("http: duplicate health probe name: " + probe.Name)
		}
		seenProbes[probe.Name] = struct{}{}
	}
	rpc, err := NewRPCHandler(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	handlerCtx, stopHandlers := context.WithCancel(context.Background())
	s := &Server{
		authentication: cfg.Authentication,
		corsOrigins:    slices.Clone(cfg.CORSOrigins),
		healthProbes:   newHealthProbeRunners(cfg.HealthProbes),
		endpoint:       cfg.Endpoint,
		rpc:            rpc,
		pluginControl:  cfg.PluginControl,
		web:            cfg.WebApplication,
		handlerCtx:     handlerCtx,
		stopHandlers:   stopHandlers,
		unstarted:      unstartedConnections{waiting: make(map[net.Conn]struct{})},
		info:           protocol.RuntimeInfo{Product: "flame", Revision: protocol.Version, Build: cfg.ServerInfo.Version},
	}
	s.httpServer = &http.Server{
		Addr:              cfg.Addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: serverReadHeaderTimeout,
		ConnState:         s.unstarted.observe,
		// No WriteTimeout — SSE streams can be arbitrarily long.
	}
	return s, nil
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(s.instrumentRequests, corsMiddleware(s.corsOrigins))

	r.NotFound(s.protectRuntime(http.NotFoundHandler()).ServeHTTP)
	r.MethodNotAllowed(s.protectRuntime(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		methods := make(map[string]bool)
		for _, route := range endpointRegistry.Endpoints {
			if !methods[route.Method] && r.Match(chi.NewRouteContext(), route.Method, request.URL.Path) {
				methods[route.Method] = true
				w.Header().Add("Allow", route.Method)
			}
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
	})).ServeHTTP)
	registerEndpoints(r, s)

	if s.web == nil {
		return s.withServerLifecycle(r)
	}
	web := s.instrumentRequests(s.web)
	return s.withServerLifecycle(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		for _, route := range endpointRegistry.Endpoints {
			root, _, _ := strings.Cut(route.Path[1:], "/")
			if request.URL.Path == "/"+root || strings.HasPrefix(request.URL.Path, "/"+root+"/") {
				r.ServeHTTP(w, request)
				return
			}
		}
		web.ServeHTTP(w, request)
	}))
}

// Runtime-owned runs are deliberately not tied to this context: canceling a
// streaming request only detaches its client.
func (s *Server) withServerLifecycle(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		interrupted := make(chan struct{})
		stop := context.AfterFunc(s.handlerCtx, func() {
			defer close(interrupted)
			cancel()
			err := http.NewResponseController(w).SetReadDeadline(time.Now())
			if err != nil && !errors.Is(err, http.ErrNotSupported) && !errors.Is(err, net.ErrClosed) {
				recordError(ctx, "http.interrupt-read", err)
			}
		})
		defer func() {
			// The response controller belongs to this handler invocation.
			if !stop() {
				<-interrupted
			}
		}()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) Start(ctx context.Context) (net.Addr, <-chan error, error) {
	var config net.ListenConfig
	listener, err := config.Listen(ctx, "tcp", s.httpServer.Addr)
	if err != nil {
		return nil, nil, err
	}
	stopped := make(chan error, 1)
	go func() { stopped <- s.httpServer.Serve(listener) }()
	return listener.Addr(), stopped, nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.stopTransport()
	return s.httpServer.Shutdown(ctx)
}

func (s *Server) Close() error {
	s.stopTransport()
	return s.httpServer.Close()
}

func (s *Server) stopTransport() {
	s.stopHandlers()
	s.unstarted.seal()
}
