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
	writeSidecar(w, http.StatusOK, s.endpoint.RuntimeInfo())
}

func (s *Server) handleLiveness(w http.ResponseWriter, _ *http.Request) {
	writeSidecar(w, http.StatusOK, LivenessStatus{Live: true})
}

func (s *Server) handleReadiness(w http.ResponseWriter, r *http.Request) {
	if err := s.endpoint.CheckAdmission(r.Context()); err != nil {
		state := blocked
		if s.endpoint.Draining() {
			state = draining
		}
		writeSidecar(w, http.StatusServiceUnavailable, ReadinessStatus{State: state})
		return
	}
	writeSidecar(w, http.StatusOK, ReadinessStatus{Ready: true, State: ready})
}
