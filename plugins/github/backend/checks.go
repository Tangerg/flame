package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"net/url"
	"strconv"
	"time"

	"github.com/Tangerg/flame/plugins/github/internal/wire"
)

type checkWire struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	HeadSHA     string     `json:"head_sha"`
	Status      string     `json:"status"`
	Conclusion  *string    `json:"conclusion"`
	URL         string     `json:"html_url"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
	Output      *struct {
		Title            *string `json:"title"`
		Summary          *string `json:"summary"`
		Text             *string `json:"text"`
		AnnotationsCount *int64  `json:"annotations_count"`
	} `json:"output"`
}

func (w checkWire) admit() (wire.CheckRun, error) {
	if w.ID <= 0 || w.Name == "" || w.HeadSHA == "" || w.Status == "" || w.Output == nil || w.Output.AnnotationsCount == nil || *w.Output.AnnotationsCount < 0 {
		return wire.CheckRun{}, errors.New("github: incomplete check run representation")
	}
	result := wire.CheckRun{ID: w.ID, Name: w.Name, HeadSHA: w.HeadSHA, Status: w.Status, Conclusion: w.Conclusion, URL: w.URL, StartedAt: w.StartedAt, CompletedAt: w.CompletedAt, AnnotationsCount: *w.Output.AnnotationsCount}
	if w.Output.Title != nil {
		result.Title = *w.Output.Title
	}
	if w.Output.Summary != nil {
		result.Summary = *w.Output.Summary
	}
	if w.Output.Text != nil {
		result.Text = *w.Output.Text
	}
	return result, nil
}

func (c *connector) listChecks(ctx context.Context, input wire.CommitInput) (wire.CheckPage, error) {
	list, err := c.readCheckPage(ctx, input)
	return list.CheckPage, err
}

type checkListing struct {
	wire.CheckPage
	total int64
}

func (c *connector) readCheckPage(ctx context.Context, input wire.CommitInput) (checkListing, error) {
	repository, err := newRepository(input.Repository)
	if err != nil {
		return checkListing{}, err
	}
	current, limit := pageBounds(input.Pagination)
	parameters := pagination(current, limit)
	parameters.Set("filter", "latest")
	path := repository.apiPath() + "/commits/" + url.PathEscape(input.Ref) + "/check-runs"
	return query(ctx, c, path, parameters, func(result response) (checkListing, error) {
		var listed struct {
			TotalCount *int64      `json:"total_count"`
			CheckRuns  []checkWire `json:"check_runs"`
		}
		if err := json.Unmarshal(result.body, &listed); err != nil {
			return checkListing{}, err
		}
		if listed.TotalCount == nil || *listed.TotalCount < int64(len(listed.CheckRuns)) {
			return checkListing{}, errors.New("github: inconsistent check run count")
		}
		rows, err := admitRows(listed.CheckRuns, limit, checkWire.admit)
		if err != nil {
			return checkListing{}, err
		}
		next, err := nextPage(result.links, current)
		return checkListing{wire.CheckPage{CheckRuns: rows, NextPage: next}, *listed.TotalCount}, err
	})
}

type annotationWire struct {
	Path        string  `json:"path"`
	StartLine   int64   `json:"start_line"`
	EndLine     int64   `json:"end_line"`
	StartColumn *int64  `json:"start_column"`
	EndColumn   *int64  `json:"end_column"`
	Level       string  `json:"annotation_level"`
	Message     *string `json:"message"`
	Title       *string `json:"title"`
	RawDetails  *string `json:"raw_details"`
}

func (w annotationWire) admit() (wire.Annotation, error) {
	if w.Path == "" || w.StartLine < 1 || w.EndLine < w.StartLine || w.Level == "" || w.Message == nil {
		return wire.Annotation{}, errors.New("github: incomplete check annotation")
	}
	if w.StartColumn != nil && *w.StartColumn < 1 || w.EndColumn != nil && *w.EndColumn < 1 {
		return wire.Annotation{}, errors.New("github: invalid check annotation column")
	}
	return wire.Annotation{Path: w.Path, StartLine: w.StartLine, EndLine: w.EndLine, StartColumn: w.StartColumn, EndColumn: w.EndColumn, Level: w.Level, Message: *w.Message, Title: w.Title, RawDetails: w.RawDetails}, nil
}

func (c *connector) listAnnotations(ctx context.Context, input wire.CheckInput) (wire.AnnotationPage, error) {
	repository, err := newRepository(input.Repository)
	if err != nil {
		return wire.AnnotationPage{}, err
	}
	path := repository.apiPath() + "/check-runs/" + strconv.FormatInt(input.CheckRunID, 10) + "/annotations"
	page, err := readPage(ctx, c, path, nil, input.Pagination, annotationWire.admit)
	return wire.AnnotationPage{Annotations: page.rows, NextPage: page.next}, err
}

type statusWire struct {
	ID          int64     `json:"id"`
	State       string    `json:"state"`
	Context     string    `json:"context"`
	Description *string   `json:"description"`
	URL         *string   `json:"target_url"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (w statusWire) admit() (wire.CommitStatus, error) {
	if w.ID <= 0 || w.State == "" || w.Context == "" || w.CreatedAt.IsZero() || w.UpdatedAt.IsZero() {
		return wire.CommitStatus{}, errors.New("github: incomplete commit status representation")
	}
	return wire.CommitStatus{ID: w.ID, State: w.State, Context: w.Context, Description: w.Description, URL: w.URL, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt}, nil
}

func (c *connector) listStatuses(ctx context.Context, input wire.CommitInput) (wire.StatusPage, error) {
	repository, err := newRepository(input.Repository)
	if err != nil {
		return wire.StatusPage{}, err
	}
	path := repository.apiPath() + "/commits/" + url.PathEscape(input.Ref) + "/statuses"
	page, err := readPage(ctx, c, path, nil, input.Pagination, statusWire.admit)
	return wire.StatusPage{Statuses: page.rows, NextPage: page.next}, err
}
