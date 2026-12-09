package wire

type Agent struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Agents struct {
	Agents []Agent `json:"agents"`
}

type SendRequest struct {
	Agent   string `json:"agent" jsonschema_description:"Agent name from a2a_list_agents."`
	Message string `json:"message" jsonschema_description:"Text to send, up to 64 KiB."`
}

type TaskRequest struct {
	RequestID string `json:"requestId" jsonschema_description:"Request ID returned by a2a_send_message for the task."`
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
