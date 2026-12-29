package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Tangerg/flame/plugins/github/internal/wire"
)

type commentCollection string

const (
	issueComments  commentCollection = "issues"
	reviewComments commentCollection = "pulls"
)

type commentBody struct {
	Body string `json:"body"`
}

func newCommentBody(body string) (commentBody, error) {
	if !textPresent(body) {
		return commentBody{}, invalidInput("comment body must be nonblank")
	}
	return commentBody{body}, nil
}

func (c *connector) createComment(ctx context.Context, input wire.CreateCommentInput) (wire.Comment, error) {
	repository, err := targetRepository(input.IssueInput)
	if err != nil {
		return wire.Comment{}, err
	}
	body, err := newCommentBody(input.Body)
	if err != nil {
		return wire.Comment{}, err
	}
	return writeValue(ctx, c, http.MethodPost, fmt.Sprintf("%s/issues/%d/comments", repository.apiPath(), input.Number), body, http.StatusCreated, commentWire.admit)
}

func commentPath(input wire.CommentInput, collection commentCollection) (string, error) {
	repository, err := newRepository(input.Repository)
	if err != nil {
		return "", err
	}
	if input.CommentID <= 0 {
		return "", invalidInput("a positive comment ID is required")
	}
	return fmt.Sprintf("%s/%s/comments/%d", repository.apiPath(), collection, input.CommentID), nil
}

func (c *connector) updateComment(ctx context.Context, input wire.UpdateCommentInput) (wire.Comment, error) {
	path, err := commentPath(input.CommentInput, issueComments)
	if err != nil {
		return wire.Comment{}, err
	}
	body, err := newCommentBody(input.Body)
	if err != nil {
		return wire.Comment{}, err
	}
	return writeValue(ctx, c, http.MethodPatch, path, body, http.StatusOK, func(w commentWire) (wire.Comment, error) {
		if w.ID != input.CommentID {
			return wire.Comment{}, errors.New("github: updated comment ID differs from original target")
		}
		return w.admit()
	})
}

func (c *connector) deleteComment(ctx context.Context, input wire.CommentInput) (wire.DeletedComment, error) {
	return c.deleteCommentIn(ctx, input, issueComments)
}

func (c *connector) deleteReviewComment(ctx context.Context, input wire.CommentInput) (wire.DeletedComment, error) {
	return c.deleteCommentIn(ctx, input, reviewComments)
}

func (c *connector) deleteCommentIn(ctx context.Context, input wire.CommentInput, collection commentCollection) (wire.DeletedComment, error) {
	path, err := commentPath(input, collection)
	if err != nil {
		return wire.DeletedComment{}, err
	}
	if _, err := c.sendWrite(ctx, http.MethodDelete, path, nil, http.StatusNoContent); err != nil {
		return wire.DeletedComment{}, err
	}
	return wire.DeletedComment{ID: input.CommentID}, nil
}

func inlineComments(inputs []wire.InlineComment) ([]inlineCommentWire, error) {
	comments := make([]inlineCommentWire, len(inputs))
	for i, input := range inputs {
		comment, err := inlineComment(input)
		if err != nil {
			return nil, err
		}
		comments[i] = comment
	}
	return comments, nil
}

func inlineComment(input wire.InlineComment) (inlineCommentWire, error) {
	if _, err := newFilePath(input.Path); err != nil {
		return inlineCommentWire{}, err
	}
	if !textPresent(input.Body) || input.Line <= 0 || !input.Side.Valid() {
		return inlineCommentWire{}, invalidInput("inline comment requires a nonblank body and positive line with LEFT or RIGHT side")
	}
	if (input.StartLine == nil) != (input.StartSide == nil) {
		return inlineCommentWire{}, invalidInput("a comment range requires both a start line and a start side")
	}
	if input.StartLine != nil && (*input.StartLine <= 0 || !input.StartSide.Valid() || *input.StartSide == input.Side && *input.StartLine >= input.Line) {
		return inlineCommentWire{}, invalidInput("inline comment range is invalid")
	}
	return inlineCommentWire{Path: input.Path, Body: input.Body, Line: input.Line, Side: input.Side, StartLine: input.StartLine, StartSide: input.StartSide}, nil
}

type inlineCommentWire struct {
	Path      string         `json:"path"`
	Body      string         `json:"body"`
	Line      int64          `json:"line"`
	Side      wire.DiffSide  `json:"side"`
	StartLine *int64         `json:"start_line,omitzero"`
	StartSide *wire.DiffSide `json:"start_side,omitzero"`
}

func (c *connector) createReviewComment(ctx context.Context, input wire.CreateReviewCommentInput) (wire.ReviewComment, error) {
	repository, err := targetRepository(input.IssueInput)
	if err != nil {
		return wire.ReviewComment{}, err
	}
	if !commitSHA.MatchString(string(input.CommitID)) {
		return wire.ReviewComment{}, invalidInput("an exact inspected commit SHA is required")
	}
	location, err := inlineComment(input.Comment)
	if err != nil {
		return wire.ReviewComment{}, err
	}
	payload := struct {
		CommitID string `json:"commit_id"`
		inlineCommentWire
	}{strings.ToLower(string(input.CommitID)), location}
	return writeValue(ctx, c, http.MethodPost, fmt.Sprintf("%s/pulls/%d/comments", repository.apiPath(), input.Number), payload, http.StatusCreated, func(w reviewCommentWire) (wire.ReviewComment, error) {
		if !strings.EqualFold(w.CommitID, string(input.CommitID)) || w.Path != input.Comment.Path {
			return wire.ReviewComment{}, errors.New("github: created review comment differs from inspected commit or path")
		}
		return w.admit()
	})
}

func (c *connector) replyReviewComment(ctx context.Context, input wire.ReplyReviewCommentInput) (wire.ReviewComment, error) {
	repository, err := targetRepository(input.IssueInput)
	if err != nil {
		return wire.ReviewComment{}, err
	}
	if input.CommentID <= 0 {
		return wire.ReviewComment{}, invalidInput("a positive parent comment ID is required")
	}
	body, err := newCommentBody(input.Body)
	if err != nil {
		return wire.ReviewComment{}, err
	}
	return writeValue(ctx, c, http.MethodPost, fmt.Sprintf("%s/pulls/%d/comments/%d/replies", repository.apiPath(), input.Number, input.CommentID), body, http.StatusCreated, func(w reviewCommentWire) (wire.ReviewComment, error) {
		if w.InReplyTo == nil || *w.InReplyTo != input.CommentID {
			return wire.ReviewComment{}, errors.New("github: reply belongs to a different comment thread")
		}
		return w.admit()
	})
}

func (c *connector) updateReviewComment(ctx context.Context, input wire.UpdateCommentInput) (wire.ReviewComment, error) {
	path, err := commentPath(input.CommentInput, reviewComments)
	if err != nil {
		return wire.ReviewComment{}, err
	}
	body, err := newCommentBody(input.Body)
	if err != nil {
		return wire.ReviewComment{}, err
	}
	return writeValue(ctx, c, http.MethodPatch, path, body, http.StatusOK, func(w reviewCommentWire) (wire.ReviewComment, error) {
		if w.ID != input.CommentID {
			return wire.ReviewComment{}, errors.New("github: updated comment ID differs from original target")
		}
		return w.admit()
	})
}
