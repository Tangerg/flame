package wire

import (
	"github.com/Tangerg/flame/plugins/sandbox/internal/sandbox"
	"github.com/Tangerg/scope/jsonschema"
)

type ExecuteInput struct {
	Script        string `json:"script" jsonschema:"minLength=1" jsonschema_description:"Shell script to run with /bin/sh. It starts in the empty sandbox directory."`
	TimeoutMillis int    `json:"timeoutMillis" jsonschema:"minimum=1" jsonschema_description:"Time limit in milliseconds, up to 30000. The script is stopped when it runs out and the status is timed_out."`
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
		"script":        {MaxLength: new(uint64(sandbox.MaxScriptBytes))},
		"timeoutMillis": {Maximum: new(float64(sandbox.MaxTimeoutMillis))},
	}}
}
