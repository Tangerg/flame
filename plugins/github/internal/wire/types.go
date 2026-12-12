package wire

import "time"

type State string

const (
	Open   State = "open"
	Closed State = "closed"
)

func (State) JSONSchemaEnum() []string { return []string{string(Open), string(Closed)} }

func (s State) Valid() bool { return s == Open || s == Closed }

type Filter string

const (
	OpenOnly   = Filter(Open)
	ClosedOnly = Filter(Closed)
	AnyState   = Filter("all")
)

func (Filter) JSONSchemaEnum() []string {
	return []string{string(OpenOnly), string(ClosedOnly), string(AnyState)}
}

type Pagination struct {
	Page  int64 `json:"page,omitzero" jsonschema:"minimum=1" jsonschema_description:"Page number, starting at 1 by default. Use next_page from the previous result to continue."`
	Limit int   `json:"limit,omitzero" jsonschema:"minimum=1,maximum=100" jsonschema_description:"Results per page, from 1 to 100, defaulting to 32. Keep the same limit when continuing."`
}

type ListInput struct {
	Repository string `json:"repository" jsonschema:"minLength=3,maxLength=256" jsonschema_description:"Repository as owner/name."`
	State      Filter `json:"state,omitzero" jsonschema_description:"Filter by state, defaulting to open. Use all to include closed items."`
	Pagination
}

type IssueInput struct {
	Repository string `json:"repository" jsonschema:"minLength=3,maxLength=256" jsonschema_description:"Repository as owner/name."`
	Number     int64  `json:"number" jsonschema:"minimum=1" jsonschema_description:"Issue or pull request number."`
}

type FileInput struct {
	Repository string  `json:"repository" jsonschema:"minLength=3,maxLength=256" jsonschema_description:"Repository as owner/name."`
	Path       string  `json:"path" jsonschema:"minLength=1,maxLength=4096" jsonschema_description:"File path from the repository root, without a leading slash."`
	Ref        *string `json:"ref,omitzero" jsonschema:"minLength=1,maxLength=1024" jsonschema_description:"Branch, tag or commit SHA to read. Defaults to the repository's default branch."`
}

type Issue struct {
	ID          int64     `json:"id" jsonschema:"minimum=1"`
	Repository  string    `json:"repository"`
	Number      int64     `json:"number" jsonschema:"minimum=1"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	State       State     `json:"state"`
	URL         string    `json:"url"`
	Author      string    `json:"author"`
	PullRequest bool      `json:"pullRequest"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Labels      []string  `json:"labels"`
	Assignees   []string  `json:"assignees"`
	StateReason *string   `json:"stateReason,omitzero"`
}

type IssuePage struct {
	Issues   []Issue `json:"issues"`
	NextPage *int64  `json:"nextPage,omitzero"`
}

type File struct {
	Repository string `json:"repository"`
	Path       string `json:"path"`
	SHA        string `json:"sha"`
	URL        string `json:"url"`
	Text       string `json:"text"`
}
