package runtimefixture

import (
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// HoldModelCall signals when the external provider receives a Run request and
// leaves its outcome unknown until the request or test ends.
func HoldModelCall(t *testing.T) (string, <-chan struct{}) {
	t.Helper()
	dispatched := make(chan struct{}, 1)
	done := t.Context().Done()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request modelRequest
		if err := json.UnmarshalRead(r.Body, &request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(request.Tools) > 0 {
			select {
			case dispatched <- struct{}{}:
			case <-r.Context().Done():
				return
			}
		}
		select {
		case <-r.Context().Done():
		case <-done:
		}
	}))
	t.Cleanup(server.Close)
	return server.URL, dispatched
}

func ServeInteractiveModel(w http.ResponseWriter, r *http.Request) {
	serveModelTurn(w, r, func(request modelRequest) (modelTurn, bool) {
		for _, message := range slices.Backward(request.Messages) {
			content := string(message.Content)
			switch {
			case message.Role == wireRoleTool:
				if message.ToolCallID == "shell_branch" || message.ToolCallID == "question_branch" {
					return modelTurn{content: "review completed"}, true
				}
				return modelTurn{content: "branch completed"}, true
			case message.Role != wireRoleUser:
				continue
			case strings.Contains(content, "read separate windows"):
				return modelTurn{calls: []modelCall{
					{"read_first", "read", `{"path":"notes.txt","start_line":2,"max_lines":1}`},
					{"read_last", "read", `{"path":"notes.txt","start_line":4,"max_lines":1}`},
				}}, true
			case strings.Contains(content, "run after cancellation"):
				return modelTurn{content: "input received"}, true
			case strings.Contains(content, "exercise the shell branch"):
				return modelTurn{calls: []modelCall{{"shell_check", "shell", `{"command":"printf original","description":"Run contract checks"}`}}}, true
			case strings.Contains(content, "exercise the question branch"):
				return modelTurn{calls: []modelCall{{"questions", "ask_user", `{"questions":[{"question":"Describe intent"},{"question":"Choose platform","options":[{"label":"Linux"},{"label":"Darwin"}]},{"question":"Choose checks","options":[{"label":"Unit"},{"label":"Integration"}],"multi_select":true}]}`}}}, true
			case strings.Contains(content, "interrupt review"):
				return modelTurn{calls: []modelCall{
					{"shell_branch", "delegate_task", `{"summary":"Review command","instructions":"exercise the shell branch"}`},
					{"question_branch", "delegate_task", `{"summary":"Review questions","instructions":"exercise the question branch"}`},
				}}, true
			}
		}
		return modelTurn{content: "input received"}, true
	})
}
