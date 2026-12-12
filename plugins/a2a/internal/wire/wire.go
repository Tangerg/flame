package wire

type Agent struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Agents struct {
	Agents []Agent `json:"agents"`
}

type SendRequest struct {
	Agent   string `json:"agent" jsonschema_description:"Exact remote agent name from a2a_list_agents."`
	Message string `json:"message" jsonschema_description:"Complete message for the remote agent, up to 64 KiB. The current conversation stays private."`
}

type TaskRequest struct {
	RequestID string `json:"requestId" jsonschema_description:"Copy request_id from the a2a_send_message result for this task."`
}

type Result struct {
	RequestID string `json:"requestId"`
	Agent     string `json:"agent"`
	Kind      string `json:"kind" jsonschema:"enum=task,enum=message"`
	TaskID    string `json:"taskId,omitempty"`
	ContextID string `json:"contextId,omitempty"`
	State     string `json:"state,omitempty"`
	ValueJSON string `json:"valueJson"`
}
