package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/Tangerg/flame/plugins/github/internal/wire"
)

var commitSHA = regexp.MustCompile(wire.CommitPattern)

type mergeAcknowledgement struct {
	SHA     string `json:"sha"`
	Merged  bool   `json:"merged"`
	Message string `json:"message"`
}

func (c *connector) createPull(ctx context.Context, input wire.CreatePullInput) (wire.PullRequest, error) {
	repository, err := newRepository(input.Repository)
	if err != nil {
		return wire.PullRequest{}, err
	}
	if !textPresent(input.Title) || !textPresent(input.Head) || !textPresent(input.Base) || input.HeadRepository != nil && !textPresent(*input.HeadRepository) {
		return wire.PullRequest{}, invalidInput("PR title, head and base must be nonblank")
	}
	payload := struct {
		Title               string  `json:"title"`
		Head                string  `json:"head"`
		Base                string  `json:"base"`
		HeadRepository      *string `json:"head_repo,omitzero"`
		Body                *string `json:"body,omitzero"`
		Draft               *bool   `json:"draft,omitzero"`
		MaintainerCanModify *bool   `json:"maintainer_can_modify,omitzero"`
	}{input.Title, input.Head, input.Base, input.HeadRepository, input.Body, input.Draft, input.MaintainerCanModify}
	return writeValue(ctx, c, http.MethodPost, repository.apiPath()+"/pulls", payload, http.StatusCreated, func(w pullWire) (wire.PullRequest, error) {
		if input.MaintainerCanModify != nil && w.MaintainerCanModify == nil {
			return wire.PullRequest{}, errors.New("github: PR acknowledgement omits maintainer permissions")
		}
		return w.admit(repository)
	})
}

func (c *connector) submitReview(ctx context.Context, input wire.SubmitReviewInput) (wire.Review, error) {
	repository, err := targetRepository(input.IssueInput)
	if err != nil {
		return wire.Review{}, err
	}
	if !commitSHA.MatchString(string(input.CommitID)) {
		return wire.Review{}, invalidInput("an exact inspected review commit SHA is required")
	}
	expectedState, submittable := submittedReviewState(input.Event)
	if !submittable {
		return wire.Review{}, invalidInput("a submitted review event is required")
	}
	if input.Event != wire.Approve && (input.Body == nil || !textPresent(*input.Body)) {
		return wire.Review{}, invalidInput("COMMENT and REQUEST_CHANGES reviews require a nonblank body")
	}
	comments, err := inlineComments(input.Comments)
	if err != nil {
		return wire.Review{}, err
	}
	if !c.credential.configured() {
		return wire.Review{}, refused(refusalCredentialRequired, "a configured token is required for writes")
	}
	pull, err := c.getPull(ctx, input.IssueInput)
	if err != nil {
		if _, known := classify(err); known {
			return wire.Review{}, err
		}
		return wire.Review{}, refused(refusalNotAllowed, "current pull request head could not be verified before publishing")
	}
	if !strings.EqualFold(pull.Head.SHA, string(input.CommitID)) {
		return wire.Review{}, refused(refusalConflict, "pull request head changed since the review was inspected")
	}
	payload := struct {
		CommitID string              `json:"commit_id"`
		Event    wire.ReviewEvent    `json:"event"`
		Body     *string             `json:"body,omitzero"`
		Comments []inlineCommentWire `json:"comments,omitzero"`
	}{strings.ToLower(string(input.CommitID)), input.Event, input.Body, comments}
	return writeValue(ctx, c, http.MethodPost, fmt.Sprintf("%s/pulls/%d/reviews", repository.apiPath(), input.Number), payload, http.StatusOK, func(w reviewWire) (wire.Review, error) {
		if w.CommitID == nil || !strings.EqualFold(*w.CommitID, string(input.CommitID)) || w.State != expectedState || w.SubmittedAt == nil || w.SubmittedAt.IsZero() {
			return wire.Review{}, errors.New("github: review acknowledgement differs from submitted commit or decision")
		}
		return w.admit()
	})
}

func submittedReviewState(event wire.ReviewEvent) (string, bool) {
	switch event {
	case wire.Approve:
		return "APPROVED", true
	case wire.RequestChanges:
		return "CHANGES_REQUESTED", true
	case wire.CommentReview:
		return "COMMENTED", true
	default:
		return "", false
	}
}

func (c *connector) mergePull(ctx context.Context, input wire.MergePullInput) (wire.MergeResult, error) {
	repository, err := targetRepository(input.IssueInput)
	if err != nil {
		return wire.MergeResult{}, err
	}
	if !commitSHA.MatchString(string(input.HeadSHA)) {
		return wire.MergeResult{}, invalidInput("an exact inspected head SHA is required for merge")
	}
	if input.MergeMethod != wire.Merge && input.MergeMethod != wire.Squash && input.MergeMethod != wire.Rebase {
		return wire.MergeResult{}, invalidInput("merge method must be merge, squash or rebase")
	}
	payload := struct {
		SHA     string           `json:"sha"`
		Method  wire.MergeMethod `json:"merge_method"`
		Title   *string          `json:"commit_title,omitzero"`
		Message *string          `json:"commit_message,omitzero"`
	}{strings.ToLower(string(input.HeadSHA)), input.MergeMethod, input.CommitTitle, input.CommitMessage}
	return writeValue(ctx, c, http.MethodPut, fmt.Sprintf("%s/pulls/%d/merge", repository.apiPath(), input.Number), payload, http.StatusOK, func(w mergeAcknowledgement) (wire.MergeResult, error) {
		if !w.Merged || !commitSHA.MatchString(w.SHA) {
			return wire.MergeResult{}, errors.New("github: merge acknowledgement does not confirm a merge commit")
		}
		return wire.MergeResult{SHA: wire.CommitSHA(w.SHA), Message: w.Message}, nil
	})
}
