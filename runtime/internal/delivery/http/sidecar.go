package http

import (
	json "encoding/json/v2"
	"net/http"
)

type LivenessStatus struct {
	Live bool `json:"live"`
}

type ReadinessState string

const (
	starting ReadinessState = "starting"
	ready    ReadinessState = "ready"
	draining ReadinessState = "draining"
	blocked  ReadinessState = "blocked"
)

type ReadinessStatus struct {
	Ready        bool           `json:"ready"`
	State        ReadinessState `json:"state"`
	RetryAfterMs int64          `json:"retryAfterMs,omitzero"`
}

func writeSidecar(w http.ResponseWriter, status int, value any) {
	w.Header().Set(headerContentType, jsonUTF8MediaType)
	w.Header().Set(headerCacheControl, cacheNoStore)
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, value)
}

func (s *Server) handleInfo(w http.ResponseWriter, _ *http.Request) {
	writeSidecar(w, http.StatusOK, s.info)
}

func (s *Server) handleLiveness(w http.ResponseWriter, _ *http.Request) {
	writeSidecar(w, http.StatusOK, LivenessStatus{Live: true})
}

func (s *Server) handleReadiness(w http.ResponseWriter, r *http.Request) {
	// Cleanup stays reachable after the endpoint has stopped admitting new work.
	if !s.endpoint.AcceptsInvocations() {
		writeSidecar(w, http.StatusServiceUnavailable, ReadinessStatus{State: draining})
		return
	}
	overall := runHealthProbes(r.Context(), s.healthProbes)
	switch {
	case !s.endpoint.AcceptsInvocations():
		writeSidecar(w, http.StatusServiceUnavailable, ReadinessStatus{State: draining})
		return
	case overall != HealthOK:
		status := ReadinessStatus{State: blocked}
		if overall == HealthDegraded {
			status.RetryAfterMs = healthBudget.Milliseconds()
		}
		writeSidecar(w, http.StatusServiceUnavailable, status)
		return
	}
	writeSidecar(w, http.StatusOK, ReadinessStatus{Ready: true, State: ready})
}
