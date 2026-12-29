package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"strconv"
	"time"

	contractwire "github.com/Tangerg/flame/plugins/github/internal/wire"
)

type branchWire struct {
	Label string `json:"label"`
	Ref   string `json:"ref"`
	SHA   string `json:"sha"`
	Repo  *struct {
		FullName string `json:"full_name"`
	} `json:"repo"`
}

func (w branchWire) admit() (contractwire.Branch, error) {
	if w.Ref == "" || w.SHA == "" {
		return contractwire.Branch{}, errors.New("github: incomplete pull request branch")
	}
	result := contractwire.Branch{Label: w.Label, Ref: w.Ref, SHA: w.SHA}
	if w.Repo != nil {
		repository, err := newRepository(w.Repo.FullName)
		if err != nil {
			return contractwire.Branch{}, errors.New("github: invalid pull request branch repository")
		}
		name := repository.String()
		result.Repository = &name
	}
	return result, nil
}

type pullWire struct {
	Number              int64              `json:"number"`
	Title               string             `json:"title"`
	Body                *string            `json:"body"`
	State               contractwire.State `json:"state"`
	URL                 string             `json:"html_url"`
	User                *userWire          `json:"user"`
	Draft               *bool              `json:"draft"`
	MaintainerCanModify *bool              `json:"maintainer_can_modify"`
	Head                *branchWire        `json:"head"`
	Base                *branchWire        `json:"base"`
	UpdatedAt           time.Time          `json:"updated_at"`
	MergedAt            *time.Time         `json:"merged_at"`
	Mergeable           *bool              `json:"mergeable"`
	MergeableState      *string            `json:"mergeable_state"`
	Additions           *int64             `json:"additions"`
	Deletions           *int64             `json:"deletions"`
	ChangedFiles        *int64             `json:"changed_files"`
}

func (w pullWire) validate() error {
	if w.Number <= 0 || w.Title == "" || w.URL == "" || w.UpdatedAt.IsZero() || !w.State.Valid() || w.Draft == nil || w.Head == nil || w.Base == nil {
		return errors.New("github: incomplete pull request representation")
	}
	for _, count := range []*int64{w.Additions, w.Deletions, w.ChangedFiles} {
		if count != nil && *count < 0 {
			return errors.New("github: invalid pull request change count")
		}
	}
	return nil
}

func (w pullWire) admit(repository repository) (contractwire.PullRequest, error) {
	if err := w.validate(); err != nil {
		return contractwire.PullRequest{}, err
	}
	head, err := w.Head.admit()
	if err != nil {
		return contractwire.PullRequest{}, err
	}
	base, err := w.Base.admit()
	if err != nil {
		return contractwire.PullRequest{}, err
	}
	if base.Repository == nil || *base.Repository != repository.String() {
		return contractwire.PullRequest{}, errors.New("github: returned pull request repository differs")
	}
	result := contractwire.PullRequest{Repository: repository.String(), Number: w.Number, Title: w.Title, State: w.State, URL: w.URL, Author: author(w.User), Draft: *w.Draft, Head: head, Base: base, UpdatedAt: w.UpdatedAt, MergedAt: w.MergedAt, Mergeable: w.Mergeable, MergeableState: w.MergeableState, Additions: w.Additions, Deletions: w.Deletions, ChangedFiles: w.ChangedFiles}
	result.MaintainerCanModify = w.MaintainerCanModify
	if w.Body != nil {
		result.Body = *w.Body
	}
	return result, nil
}

func (c *connector) listPulls(ctx context.Context, input contractwire.PullListInput) (contractwire.PullPage, error) {
	repository, err := newRepository(input.Repository)
	if err != nil {
		return contractwire.PullPage{}, err
	}
	filters := recentlyUpdated(input.State)
	if input.Base != nil {
		filters.Set("base", *input.Base)
	}
	if input.Head != nil {
		filters.Set("head", *input.Head)
	}
	page, err := readPage(ctx, c, repository.apiPath()+"/pulls", filters, input.Pagination, func(wire pullWire) (contractwire.PullRequest, error) { return wire.admit(repository) })
	return contractwire.PullPage{PullRequests: page.rows, NextPage: page.next}, err
}

func (c *connector) getPull(ctx context.Context, input contractwire.IssueInput) (contractwire.PullRequest, error) {
	repository, err := newRepository(input.Repository)
	if err != nil {
		return contractwire.PullRequest{}, err
	}
	return query(ctx, c, repository.apiPath()+"/pulls/"+strconv.FormatInt(input.Number, 10), nil, func(result response) (contractwire.PullRequest, error) {
		var wire pullWire
		if err := json.Unmarshal(result.body, &wire); err != nil {
			return contractwire.PullRequest{}, err
		}
		if wire.Number != input.Number || wire.Additions == nil || wire.Deletions == nil || wire.ChangedFiles == nil {
			return contractwire.PullRequest{}, errors.New("github: inconsistent pull request detail")
		}
		return wire.admit(repository)
	})
}

func (c *connector) listPullFiles(ctx context.Context, input contractwire.ThreadInput) (contractwire.FilePage, error) {
	repository, err := newRepository(input.Repository)
	if err != nil {
		return contractwire.FilePage{}, err
	}
	const fileLimit = 3000
	current, limit := pageBounds(input.Pagination)
	if current > int64((fileLimit-1)/limit+1) {
		return contractwire.FilePage{}, refused(refusalInvalidQuery, "pull request files are limited to the first 3000 entries")
	}
	path := repository.apiPath() + "/pulls/" + strconv.FormatInt(input.Number, 10) + "/files"
	page, err := readPage(ctx, c, path, nil, input.Pagination, func(wire struct {
		Path         string  `json:"filename"`
		PreviousPath *string `json:"previous_filename"`
		SHA          string  `json:"sha"`
		Status       string  `json:"status"`
		Additions    *int64  `json:"additions"`
		Deletions    *int64  `json:"deletions"`
		Changes      *int64  `json:"changes"`
		Patch        *string `json:"patch"`
	}) (contractwire.ChangedFile, error) {
		if wire.Path == "" || wire.SHA == "" || wire.Status == "" || wire.Additions == nil || *wire.Additions < 0 || wire.Deletions == nil || *wire.Deletions < 0 || wire.Changes == nil || *wire.Changes < 0 {
			return contractwire.ChangedFile{}, errors.New("github: incomplete changed file representation")
		}
		return contractwire.ChangedFile{Path: wire.Path, PreviousPath: wire.PreviousPath, SHA: wire.SHA, Status: wire.Status, Additions: *wire.Additions, Deletions: *wire.Deletions, Changes: *wire.Changes, Patch: wire.Patch}, nil
	})
	result := contractwire.FilePage{Files: page.rows, NextPage: page.next, LimitReached: (current-1)*int64(limit)+int64(len(page.rows)) >= fileLimit}
	if result.LimitReached {
		result.NextPage = nil
	}
	return result, err
}
