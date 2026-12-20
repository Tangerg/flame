package http

import (
	"net/http"
	"time"

	"github.com/go-chi/cors"
)

const corsPreflightCacheLifetime = 10 * time.Minute

func DefaultCORSOrigins() []string {
	return []string{
		"wails://localhost",      // Wails macOS/Linux asset server
		"http://wails.localhost", // Wails Windows asset server
		"http://127.0.0.1:5174",  // repository Wails/Vite dev task
		"http://localhost:5173",  // standalone Vite default
	}
}

func corsMiddleware(origins []string) func(http.Handler) http.Handler {
	if len(origins) == 0 {
		return func(next http.Handler) http.Handler { return next }
	}
	opts := cors.Options{
		AllowedMethods: []string{http.MethodGet, http.MethodPost, http.MethodOptions},
		// Browser tracing injects traceparent unconditionally, so omitting the trace
		// headers would fail preflight for every method.
		AllowedHeaders: append(requestHeaders(), "traceparent", "tracestate", "baggage"),
		ExposedHeaders: []string{headerRequestID, headerRevision, headerMethod, headerScope, headerSHA256, "ETag", "Content-Disposition", "Content-Range", "Accept-Ranges"},
		AllowedOrigins: origins,
		MaxAge:         int(corsPreflightCacheLifetime / time.Second),
	}
	return cors.Handler(opts)
}
