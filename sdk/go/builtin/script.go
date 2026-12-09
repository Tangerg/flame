package builtin

type ScriptArguments struct {
	Summary string   `json:"summary" jsonschema:"minLength=1,maxLength=80,pattern=^[^[:space:]](.*[^[:space:]])?$" jsonschema_description:"A 3-5 word label for what the script reads, shown to the user, such as Count TODOs per package."`
	Script  string   `json:"script" jsonschema:"minLength=1,maxLength=65536" jsonschema_description:"JavaScript body of an async function. Use await for tool calls and return only the result you need."`
	Tools   []string `json:"tools" jsonschema:"minItems=1" jsonschema_description:"Exact names of the read-only tools the script calls; it can call only these."`
}
