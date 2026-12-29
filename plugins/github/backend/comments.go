package main

import (
	"context"
	"errors"
	"strconv"
	"time"

	contractwire "github.com/Tangerg/flame/plugins/github/internal/wire"
)

type commentWire struct {
	ID        int64     `json:"id"`
	URL       string    `json:"html_url"`
	User      *userWire `json:"user"`
	Body      *string   `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (w commentWire) admit() (contractwire.Comment, error) {
	if w.ID <= 0 || w.URL == "" || w.Body == nil || w.CreatedAt.IsZero() || w.UpdatedAt.IsZero() {
		return contractwire.Comment{}, errors.New("github: incomplete comment representation")
	}
	return contractwire.Comment{ID: w.ID, URL: w.URL, Author: author(w.User), Body: *w.Body, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt}, nil
}

func (c *connector) listComments(ctx context.Context, input contractwire.ThreadInput) (contractwire.CommentPage, error) {
	repository, err := newRepository(input.Repository)
	if err != nil {
		return contractwire.CommentPage{}, err
	}
	path := repository.apiPath() + "/issues/" + strconv.FormatInt(input.Number, 10) + "/comments"
	page, err := readPage(ctx, c, path, nil, input.Pagination, commentWire.admit)
	return contractwire.CommentPage{Comments: page.rows, NextPage: page.next}, err
}

type reviewWire struct {
	ID          int64      `json:"id"`
	URL         string     `json:"html_url"`
	User        *userWire  `json:"user"`
	Body        *string    `json:"body"`
	State       string     `json:"state"`
	CommitID    *string    `json:"commit_id"`
	SubmittedAt *time.Time `json:"submitted_at"`
}

func (w reviewWire) admit() (contractwire.Review, error) {
	if w.ID <= 0 || w.URL == "" || w.Body == nil || w.State == "" {
		return contractwire.Review{}, errors.New("github: incomplete review representation")
	}
	return contractwire.Review{ID: w.ID, URL: w.URL, Author: author(w.User), Body: *w.Body, State: w.State, CommitID: w.CommitID, SubmittedAt: w.SubmittedAt}, nil
}

func (c *connector) listReviews(ctx context.Context, input contractwire.ThreadInput) (contractwire.ReviewPage, error) {
	repository, err := newRepository(input.Repository)
	if err != nil {
		return contractwire.ReviewPage{}, err
	}
	path := repository.apiPath() + "/pulls/" + strconv.FormatInt(input.Number, 10) + "/reviews"
	page, err := readPage(ctx, c, path, nil, input.Pagination, reviewWire.admit)
	return contractwire.ReviewPage{Reviews: page.rows, NextPage: page.next}, err
}

type reviewCommentWire struct {
	commentWire
	ReviewID         int64   `json:"pull_request_review_id"`
	Path             string  `json:"path"`
	DiffHunk         string  `json:"diff_hunk"`
	CommitID         string  `json:"commit_id"`
	OriginalCommitID string  `json:"original_commit_id"`
	Line             *int64  `json:"line"`
	OriginalLine     *int64  `json:"original_line"`
	Side             string  `json:"side"`
	StartLine        *int64  `json:"start_line"`
	StartSide        *string `json:"start_side"`
	InReplyTo        *int64  `json:"in_reply_to_id"`
}

func (w reviewCommentWire) admit() (contractwire.ReviewComment, error) {
	comment, err := w.commentWire.admit()
	if err != nil {
		return contractwire.ReviewComment{}, err
	}
	if w.ReviewID <= 0 || w.Path == "" || w.CommitID == "" || w.OriginalCommitID == "" {
		return contractwire.ReviewComment{}, errors.New("github: incomplete review comment context")
	}
	return contractwire.ReviewComment{Comment: comment, ReviewID: w.ReviewID, Path: w.Path, DiffHunk: w.DiffHunk, CommitID: w.CommitID, OriginalCommitID: w.OriginalCommitID, Line: w.Line, OriginalLine: w.OriginalLine, Side: w.Side, StartLine: w.StartLine, StartSide: w.StartSide, InReplyTo: w.InReplyTo}, nil
}

func (c *connector) listReviewComments(ctx context.Context, input contractwire.ThreadInput) (contractwire.ReviewCommentPage, error) {
	repository, err := newRepository(input.Repository)
	if err != nil {
		return contractwire.ReviewCommentPage{}, err
	}
	path := repository.apiPath() + "/pulls/" + strconv.FormatInt(input.Number, 10) + "/comments"
	filters := ordered("created", "asc")
	page, err := readPage(ctx, c, path, filters, input.Pagination, reviewCommentWire.admit)
	return contractwire.ReviewCommentPage{Comments: page.rows, NextPage: page.next}, err
}
