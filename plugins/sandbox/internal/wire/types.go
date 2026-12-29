package wire

import (
	scriptsandbox "github.com/Tangerg/flame/plugins/sandbox/internal/sandbox"
	"github.com/Tangerg/scope/jsonschema"
)

type ExecuteInput struct {
	Script        string `json:"script" jsonschema:"minLength=1" jsonschema_description:"Self-contained /bin/sh script, up to 64 KiB. Include any input data it needs."`
	TimeoutMillis int    `json:"timeoutMillis" jsonschema:"minimum=1" jsonschema_description:"Time limit in milliseconds, from 1 to 30000. The script stops when the time runs out."`
}

type Limits struct {
	Available              bool   `json:"available"`
	Platform               string `json:"platform"`
	MaxScriptBytes         int    `json:"maxScriptBytes"`
	MaxTimeoutMillis       int    `json:"maxTimeoutMillis"`
	RetainedBytesPerStream int    `json:"retainedBytesPerStream"`
}

func (ExecuteInput) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"script":        {MaxLength: new(uint64(scriptsandbox.MaxScriptBytes))},
		"timeoutMillis": {Maximum: new(float64(scriptsandbox.MaxTimeoutMillis))},
	}}
}
