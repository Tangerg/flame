package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"net/url"
	"strconv"
	"time"

	contractwire "github.com/Tangerg/flame/plugins/github/internal/wire"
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

func (w checkWire) admit() (contractwire.CheckRun, error) {
	if w.ID <= 0 || w.Name == "" || w.HeadSHA == "" || w.Status == "" || w.Output == nil || w.Output.AnnotationsCount == nil || *w.Output.AnnotationsCount < 0 {
		return contractwire.CheckRun{}, errors.New("github: incomplete check run representation")
	}
	result := contractwire.CheckRun{ID: w.ID, Name: w.Name, HeadSHA: w.HeadSHA, Status: w.Status, Conclusion: w.Conclusion, URL: w.URL, StartedAt: w.StartedAt, CompletedAt: w.CompletedAt, AnnotationsCount: *w.Output.AnnotationsCount}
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

func (c *connector) listChecks(ctx context.Context, input contractwire.CommitInput) (contractwire.CheckPage, error) {
	list, err := c.readCheckPage(ctx, input)
	return list.CheckPage, err
}

type checkListing struct {
	contractwire.CheckPage
	total int64
}

func (c *connector) readCheckPage(ctx context.Context, input contractwire.CommitInput) (checkListing, error) {
	repository, err := newRepository(input.Repository)
	if err != nil {
		return checkListing{}, err
	}
	current, limit := pageBounds(input.Pagination)
	parameters := pagination(current, limit)
	parameters.Set("filter", "latest")
	path := repository.apiPath() + "/commits/" + url.PathEscape(input.Ref) + "/check-runs"
	return query(ctx, c, path, parameters, func(result response) (checkListing, error) {
		var wire struct {
			TotalCount *int64      `json:"total_count"`
			CheckRuns  []checkWire `json:"check_runs"`
		}
		if err := json.Unmarshal(result.body, &wire); err != nil {
			return checkListing{}, err
		}
		if wire.TotalCount == nil || *wire.TotalCount < int64(len(wire.CheckRuns)) {
			return checkListing{}, errors.New("github: inconsistent check run count")
		}
		rows, err := admitRows(wire.CheckRuns, limit, checkWire.admit)
		if err != nil {
			return checkListing{}, err
		}
		next, err := nextPage(result.links, current)
		return checkListing{contractwire.CheckPage{CheckRuns: rows, NextPage: next}, *wire.TotalCount}, err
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

func (w annotationWire) admit() (contractwire.Annotation, error) {
	if w.Path == "" || w.StartLine < 1 || w.EndLine < w.StartLine || w.Level == "" || w.Message == nil {
		return contractwire.Annotation{}, errors.New("github: incomplete check annotation")
	}
	if w.StartColumn != nil && *w.StartColumn < 1 || w.EndColumn != nil && *w.EndColumn < 1 {
		return contractwire.Annotation{}, errors.New("github: invalid check annotation column")
	}
	return contractwire.Annotation{Path: w.Path, StartLine: w.StartLine, EndLine: w.EndLine, StartColumn: w.StartColumn, EndColumn: w.EndColumn, Level: w.Level, Message: *w.Message, Title: w.Title, RawDetails: w.RawDetails}, nil
}

func (c *connector) listAnnotations(ctx context.Context, input contractwire.CheckInput) (contractwire.AnnotationPage, error) {
	repository, err := newRepository(input.Repository)
	if err != nil {
		return contractwire.AnnotationPage{}, err
	}
	path := repository.apiPath() + "/check-runs/" + strconv.FormatInt(input.CheckRunID, 10) + "/annotations"
	page, err := readPage(ctx, c, path, nil, input.Pagination, annotationWire.admit)
	return contractwire.AnnotationPage{Annotations: page.rows, NextPage: page.next}, err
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

func (w statusWire) admit() (contractwire.CommitStatus, error) {
	if w.ID <= 0 || w.State == "" || w.Context == "" || w.CreatedAt.IsZero() || w.UpdatedAt.IsZero() {
		return contractwire.CommitStatus{}, errors.New("github: incomplete commit status representation")
	}
	return contractwire.CommitStatus{ID: w.ID, State: w.State, Context: w.Context, Description: w.Description, URL: w.URL, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt}, nil
}

func (c *connector) listStatuses(ctx context.Context, input contractwire.CommitInput) (contractwire.StatusPage, error) {
	repository, err := newRepository(input.Repository)
	if err != nil {
		return contractwire.StatusPage{}, err
	}
	path := repository.apiPath() + "/commits/" + url.PathEscape(input.Ref) + "/statuses"
	page, err := readPage(ctx, c, path, nil, input.Pagination, statusWire.admit)
	return contractwire.StatusPage{Statuses: page.rows, NextPage: page.next}, err
}
