package wire

import "github.com/Tangerg/scope/jsonschema"

const (
	maxBodyRunes  = 65_536
	maxTitleRunes = 256
	MaxWriteBytes = 1 << 20
	CommitPattern = `^[0-9a-fA-F]{40}$`
)

type CommitSHA string

func (CommitSHA) JSONSchemaPattern() string { return CommitPattern }

type CreateIssueInput struct {
	Repository string   `json:"repository" jsonschema:"minLength=3,maxLength=256" jsonschema_description:"Repository as owner/name."`
	Title      string   `json:"title" jsonschema:"minLength=1" jsonschema_description:"Issue title."`
	Body       *string  `json:"body,omitzero" jsonschema_description:"Issue description in Markdown. Omit to leave it empty."`
	Labels     []string `json:"labels,omitzero" jsonschema_description:"Label names to add. Omit for none."`
	Assignees  []string `json:"assignees,omitzero" jsonschema_description:"GitHub usernames to assign. Omit for none."`
}

type StateReason string

const (
	Completed  StateReason = "completed"
	NotPlanned StateReason = "not_planned"
	Duplicate  StateReason = "duplicate"
	Reopened   StateReason = "reopened"
)

func (StateReason) JSONSchemaEnum() []string {
	return []string{string(Completed), string(NotPlanned), string(Duplicate), string(Reopened)}
}

func (r StateReason) State() (State, bool) {
	switch r {
	case Completed, NotPlanned, Duplicate:
		return Closed, true
	case Reopened:
		return Open, true
	default:
		return "", false
	}
}

type UpdateIssueInput struct {
	IssueInput
	Title            *string      `json:"title,omitzero" jsonschema:"minLength=1" jsonschema_description:"New title. Omit to keep the current one."`
	Body             *string      `json:"body,omitzero" jsonschema_description:"New description in Markdown; an empty string clears it. Omit to keep the current one."`
	State            *State       `json:"state,omitzero" jsonschema_description:"New state, open or closed. Omit to keep the current state."`
	StateReason      *StateReason `json:"stateReason,omitzero" jsonschema_description:"Reason for the state change: completed, not_planned or duplicate when closing, reopened when reopening. Requires state."`
	DuplicateIssueID *int64       `json:"duplicateIssueId,omitzero" jsonschema:"minimum=1" jsonschema_description:"ID, not number, of the issue this one duplicates. Required when stateReason is duplicate."`
	Labels           *[]string    `json:"labels,omitzero" jsonschema_description:"Replacement label names; an empty list removes all labels. Omit to keep the current labels."`
	Assignees        *[]string    `json:"assignees,omitzero" jsonschema_description:"Replacement assignee usernames; an empty list removes all assignees. Omit to keep the current assignees."`
}

type CreateCommentInput struct {
	IssueInput
	Body string `json:"body" jsonschema:"minLength=1" jsonschema_description:"Comment text in Markdown."`
}

type CommentInput struct {
	Repository string `json:"repository" jsonschema:"minLength=3,maxLength=256" jsonschema_description:"Repository as owner/name."`
	CommentID  int64  `json:"commentId" jsonschema:"minimum=1" jsonschema_description:"ID of the comment, as returned when listing comments."`
}

type UpdateCommentInput struct {
	CommentInput
	Body string `json:"body" jsonschema:"minLength=1" jsonschema_description:"New comment text in Markdown. It replaces the current text."`
}

type DeletedComment struct {
	ID int64 `json:"id" jsonschema:"minimum=1"`
}

type CreatePullInput struct {
	Repository          string  `json:"repository" jsonschema:"minLength=3,maxLength=256" jsonschema_description:"Repository as owner/name."`
	Title               string  `json:"title" jsonschema:"minLength=1" jsonschema_description:"Pull request title."`
	Head                string  `json:"head" jsonschema:"minLength=1,maxLength=1024" jsonschema_description:"Branch with the changes. Write owner:branch for a branch in a fork."`
	Base                string  `json:"base" jsonschema:"minLength=1,maxLength=1024" jsonschema_description:"Branch to merge the changes into, such as main."`
	HeadRepository      *string `json:"headRepository,omitzero" jsonschema:"minLength=1" jsonschema_description:"Repository that holds the head branch. Needed only when it is a different repository owned by the same organization."`
	Body                *string `json:"body,omitzero" jsonschema_description:"Pull request description in Markdown. Omit to leave it empty."`
	Draft               *bool   `json:"draft,omitzero" jsonschema_description:"Open the pull request as a draft. Defaults to false."`
	MaintainerCanModify *bool   `json:"maintainerCanModify,omitzero" jsonschema_description:"Whether maintainers of the base repository may push to the head branch. Omit to use GitHub's default."`
}

type ReviewEvent string

const (
	Approve        ReviewEvent = "APPROVE"
	RequestChanges ReviewEvent = "REQUEST_CHANGES"
	CommentReview  ReviewEvent = "COMMENT"
)

func (ReviewEvent) JSONSchemaEnum() []string {
	return []string{string(Approve), string(RequestChanges), string(CommentReview)}
}

type DiffSide string

const (
	Left  DiffSide = "LEFT"
	Right DiffSide = "RIGHT"
)

func (DiffSide) JSONSchemaEnum() []string { return []string{string(Left), string(Right)} }

func (s DiffSide) Valid() bool { return s == Left || s == Right }

type InlineComment struct {
	Path      string    `json:"path" jsonschema:"minLength=1,maxLength=4096" jsonschema_description:"Path of a changed file, from the repository root."`
	Body      string    `json:"body" jsonschema:"minLength=1" jsonschema_description:"Comment text in Markdown."`
	Line      int64     `json:"line" jsonschema:"minimum=1" jsonschema_description:"Line the comment applies to, or the last line of a range, numbered as in the file on the chosen side."`
	Side      DiffSide  `json:"side" jsonschema_description:"Side of the diff: RIGHT for added or unchanged lines in the new file, LEFT for removed lines in the old file."`
	StartLine *int64    `json:"startLine,omitzero" jsonschema:"minimum=1" jsonschema_description:"First line of a multi-line comment. Omit for a single line."`
	StartSide *DiffSide `json:"startSide,omitzero" jsonschema_description:"Side of the diff for startLine. Required with startLine."`
}

type SubmitReviewInput struct {
	IssueInput
	CommitID CommitSHA       `json:"commitId" jsonschema:"minLength=1" jsonschema_description:"Head SHA of the pull request you reviewed. The review is refused if the pull request has newer commits."`
	Event    ReviewEvent     `json:"event" jsonschema_description:"Review decision: APPROVE, REQUEST_CHANGES or COMMENT."`
	Body     *string         `json:"body,omitzero" jsonschema_description:"Review summary in Markdown. Required for REQUEST_CHANGES and COMMENT."`
	Comments []InlineComment `json:"comments,omitzero" jsonschema_description:"Inline comments to publish with the review. Omit for none."`
}

type CreateReviewCommentInput struct {
	IssueInput
	CommitID CommitSHA     `json:"commitId" jsonschema:"minLength=1" jsonschema_description:"Commit SHA the comment applies to, normally the pull request's head SHA."`
	Comment  InlineComment `json:"comment" jsonschema_description:"Where the comment goes and what it says."`
}

type ReplyReviewCommentInput struct {
	IssueInput
	CommentID int64  `json:"commentId" jsonschema:"minimum=1" jsonschema_description:"ID of the first comment in the thread to reply to."`
	Body      string `json:"body" jsonschema:"minLength=1" jsonschema_description:"Reply text in Markdown."`
}

type MergeMethod string

const (
	Merge  MergeMethod = "merge"
	Squash MergeMethod = "squash"
	Rebase MergeMethod = "rebase"
)

func (MergeMethod) JSONSchemaEnum() []string {
	return []string{string(Merge), string(Squash), string(Rebase)}
}

type MergePullInput struct {
	IssueInput
	HeadSHA       CommitSHA   `json:"headSha" jsonschema:"minLength=1" jsonschema_description:"Head SHA of the pull request you checked. The merge is refused if the head has changed."`
	MergeMethod   MergeMethod `json:"mergeMethod" jsonschema_description:"How to merge: merge adds a merge commit, squash combines the commits into one and rebase replays them onto the base branch."`
	CommitTitle   *string     `json:"commitTitle,omitzero" jsonschema_description:"Title of the merge or squash commit. Omit to use GitHub's default."`
	CommitMessage *string     `json:"commitMessage,omitzero" jsonschema_description:"Message of the merge or squash commit. Omit to use GitHub's default."`
}

type MergeResult struct {
	SHA     CommitSHA `json:"sha"`
	Message string    `json:"message"`
}

func bodyBounds(field string) jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		field: {MaxLength: new(uint64(maxBodyRunes))},
	}}
}

func titleAndBodyBounds(title, body string) jsonschema.Constraints {
	bounds := bodyBounds(body)
	bounds.Properties[title] = jsonschema.Constraints{MaxLength: new(uint64(maxTitleRunes))}
	return bounds
}

func (CreateIssueInput) JSONSchemaConstraints() jsonschema.Constraints {
	return titleAndBodyBounds("title", "body")
}

func (UpdateIssueInput) JSONSchemaConstraints() jsonschema.Constraints {
	return titleAndBodyBounds("title", "body")
}

func (CreatePullInput) JSONSchemaConstraints() jsonschema.Constraints {
	return titleAndBodyBounds("title", "body")
}

func (CreateCommentInput) JSONSchemaConstraints() jsonschema.Constraints {
	return bodyBounds("body")
}

func (UpdateCommentInput) JSONSchemaConstraints() jsonschema.Constraints {
	return bodyBounds("body")
}

func (InlineComment) JSONSchemaConstraints() jsonschema.Constraints {
	return bodyBounds("body")
}

func (SubmitReviewInput) JSONSchemaConstraints() jsonschema.Constraints {
	return bodyBounds("body")
}

func (ReplyReviewCommentInput) JSONSchemaConstraints() jsonschema.Constraints {
	return bodyBounds("body")
}

func (MergePullInput) JSONSchemaConstraints() jsonschema.Constraints {
	return titleAndBodyBounds("commitTitle", "commitMessage")
}
