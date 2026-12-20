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
	ready   ReadinessState = "ready"
	blocked ReadinessState = "blocked"
)

type ReadinessStatus struct {
	Ready bool           `json:"ready"`
	State ReadinessState `json:"state"`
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
	overall := runHealthProbes(r.Context(), s.healthProbes)
	if overall != HealthOK {
		writeSidecar(w, http.StatusServiceUnavailable, ReadinessStatus{State: blocked})
		return
	}
	writeSidecar(w, http.StatusOK, ReadinessStatus{Ready: true, State: ready})
}
