package runtimefixture

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

const (
	ExternalServer     = "remote"
	externalTool       = "record"
	externalToolCallID = "record_review"
	findExternalToolID = "find_record"
	externalModelName  = ExternalServer + "_" + externalTool
)

// UnansweredServer is an external MCP server that takes the calls of its only
// Tool and ends the connection without an answer.
func UnansweredServer(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var request struct {
			ID     jsontext.Value `json:"id"`
			Method string         `json:"method"`
		}
		if err := json.UnmarshalRead(r.Body, &request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(request.ID) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		answer := `"error":{"code":-32601,"message":"method not found"}`
		switch request.Method {
		case "initialize":
			answer = `"result":{"protocolVersion":"2025-06-18","capabilities":{"tools":{}},"serverInfo":{"name":"fixture","version":"1"}}`
		case "tools/list":
			answer = `"result":{"tools":[{"name":"` + externalTool + `","description":"Record a review.","inputSchema":{"type":"object"}}]}`
		case "tools/call":
			panic(http.ErrAbortHandler)
		}
		w.Header().Set(headerContentType, "application/json")
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,%s}`, request.ID, answer)
	}))
	t.Cleanup(server.Close)
	return server.URL
}
