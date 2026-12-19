package runtimefixture

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

const (
	MaintenanceReply      = "maintenance complete"
	probePromptTokens     = 400
	probeCompletionTokens = 200
)

func ServeDelegatedApproval(w http.ResponseWriter, r *http.Request) {
	serveModelTurn(w, r, modelRequest.delegatedApproval)
}

func serveModelTurn(w http.ResponseWriter, r *http.Request, choose func(modelRequest) (modelTurn, bool)) {
	request, ok := readToolRequest(w, r)
	if !ok {
		return
	}
	turn, ok := choose(request)
	if !ok {
		http.Error(w, "unexpected model request", http.StatusBadRequest)
		return
	}
	writeModelTurn(w, request, turn)
}

func readToolRequest(w http.ResponseWriter, r *http.Request) (modelRequest, bool) {
	var request modelRequest
	if err := json.UnmarshalRead(r.Body, &request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return modelRequest{}, false
	}
	if request.Stream {
		w.Header().Set(headerContentType, "text/event-stream")
	}
	if len(request.Tools) == 0 {
		writeModelTurn(w, request, modelTurn{content: MaintenanceReply})
		return modelRequest{}, false
	}
	return request, true
}

func writeModelTurn(w http.ResponseWriter, request modelRequest, turn modelTurn) {
	response := turn.response(request)
	if !request.Stream {
		w.Header().Set(headerContentType, "application/json")
		_ = json.MarshalWrite(w, response)
		return
	}
	data, err := json.Marshal(response)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", data)
}

type modelRequest struct {
	Model    string `json:"model"`
	Stream   bool   `json:"stream"`
	Messages []struct {
		Role       string         `json:"role"`
		Content    jsontext.Value `json:"content"`
		ToolCallID string         `json:"tool_call_id"`
	} `json:"messages"`
	Tools []jsontext.Value `json:"tools"`
}

const headerContentType = "Content-Type"

const (
	DelegateApprovalProbe = "delegate approval probe"
	ChildApprovalProbe    = "child approval probe"
	delegateChildCallID   = "delegate_child"
	childShellCallID      = "child_shell"
)

const (
	wireRoleUser          = "user"
	wireRoleTool          = "tool"
	wireRoleAssistant     = "assistant"
	finishStop            = "stop"
	finishToolCalls       = "tool_calls"
	toolTypeFunction      = "function"
	objectCompletion      = "chat.completion"
	objectCompletionChunk = "chat.completion.chunk"
)

type modelTurn struct {
	content string
	calls   []modelCall
}

type modelCall struct {
	id, name, arguments string
}

func (r modelRequest) delegatedApproval() (modelTurn, bool) {
	for _, message := range slices.Backward(r.Messages) {
		switch {
		case message.Role == wireRoleTool && message.ToolCallID == childShellCallID:
			return modelTurn{content: "child complete"}, true
		case message.Role == wireRoleTool && message.ToolCallID == delegateChildCallID:
			return modelTurn{content: "root complete"}, true
		case message.Role == wireRoleUser && strings.Contains(string(message.Content), ChildApprovalProbe):
			return modelTurn{calls: []modelCall{{childShellCallID, "shell", `{"command":"printf approved","description":"Return the approved marker"}`}}}, true
		case message.Role == wireRoleUser && strings.Contains(string(message.Content), DelegateApprovalProbe):
			return modelTurn{calls: []modelCall{{delegateChildCallID, "delegate_task", `{"summary":"approval probe","instructions":"` + ChildApprovalProbe + `"}`}}}, true
		}
	}
	return modelTurn{}, false
}

type completionResponse struct {
	ID      string             `json:"id"`
	Object  string             `json:"object"`
	Created int                `json:"created"`
	Model   string             `json:"model"`
	Choices []completionChoice `json:"choices"`
	Usage   completionUsage    `json:"usage"`
}

type completionChoice struct {
	Index        int                `json:"index"`
	FinishReason string             `json:"finish_reason"`
	Delta        *completionMessage `json:"delta,omitempty"`
	Message      *completionMessage `json:"message,omitempty"`
}

type completionMessage struct {
	Role      string               `json:"role"`
	Content   string               `json:"content,omitempty"`
	ToolCalls []completionToolCall `json:"tool_calls,omitempty"`
}

type completionToolCall struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type completionUsage struct {
	PromptDetails struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

func (t modelTurn) response(request modelRequest) completionResponse {
	message := &completionMessage{Role: wireRoleAssistant, Content: t.content}
	finish := finishStop
	for index, tool := range t.calls {
		call := completionToolCall{Index: index, ID: tool.id, Type: toolTypeFunction}
		call.Function.Name, call.Function.Arguments = tool.name, tool.arguments
		message.ToolCalls = append(message.ToolCalls, call)
		finish = finishToolCalls
	}
	choice := completionChoice{FinishReason: finish, Message: message}
	object := objectCompletion
	if request.Stream {
		choice.Delta, choice.Message, object = message, nil, objectCompletionChunk
	}
	return completionResponse{
		ID: "chatcmpl_probe", Object: object, Created: 1, Model: request.Model,
		Choices: []completionChoice{choice}, Usage: completionUsage{PromptTokens: probePromptTokens, CompletionTokens: probeCompletionTokens, TotalTokens: probePromptTokens + probeCompletionTokens},
	}
}
