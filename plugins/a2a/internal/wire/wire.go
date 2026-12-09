package wire

type Agent struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Agents struct {
	Agents []Agent `json:"agents"`
}

type SendRequest struct {
	Agent   string `json:"agent" jsonschema_description:"Name of the agent to message, as listed by a2a_list_agents."`
	Message string `json:"message" jsonschema_description:"Text to send, up to 64 KiB. Include all the context the agent needs, because it cannot see this conversation."`
}

type TaskRequest struct {
	RequestID string `json:"requestId" jsonschema_description:"The requestId returned by a2a_send_message, copied exactly."`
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
