package builtin

type SearchToolsArguments struct {
	Names []string `json:"names,omitempty" jsonschema:"minItems=1,maxItems=20" jsonschema_description:"Exact tool names from the directory, including any suffix. Use instead of query to load up to 20 tools together."`
	Query string   `json:"query,omitempty" jsonschema:"minLength=1,maxLength=4096" jsonschema_description:"Action and object in the directory's language, such as edit spreadsheet. Prefix a required keyword with +."`
	Limit *int     `json:"limit,omitzero" jsonschema:"minimum=1,maximum=20" jsonschema_description:"Maximum matches for a keyword query, from 1 to 20. Defaults to 5 and applies only to query."`
}

type SearchToolsResult struct {
	Names   []string `json:"names"`
	Message string   `json:"message"`
}
