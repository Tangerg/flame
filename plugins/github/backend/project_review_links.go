package main

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"strings"

	"github.com/Tangerg/flame/plugins/github/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/frame/sdk/go/sqlite"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

const projectReviewLinksSchema = `CREATE TABLE IF NOT EXISTS project_review_links (
	project_id TEXT PRIMARY KEY,
	revision INTEGER NOT NULL CHECK(revision > 0),
	links TEXT NOT NULL CHECK(json_valid(links))
)`

func (s *store) reviewLinks(ctx context.Context, project identity.ProjectID) (wire.ProjectReviewLinks, error) {
	result := wire.ProjectReviewLinks{Links: []wire.ReviewWorkInput{}}
	err := s.db.Read(ctx, func(reader sqlite.Reader) error {
		var links string
		err := reader.QueryRowContext(ctx, `SELECT revision, links FROM project_review_links WHERE project_id=?`, project).Scan(&result.Revision, &links)
		if err != nil {
			return err
		}
		return json.Unmarshal([]byte(links), &result.Links, json.RejectUnknownMembers(true))
	})
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return result, err
}

func (c *connector) checkoutReview(ctx context.Context, input wire.CheckoutReviewInput) (wire.CheckoutReviewResult, error) {
	var result wire.CheckoutReviewResult
	project, err := identity.ParseProject(input.ProjectID)
	if err != nil {
		return result, refused(refusalInvalidRequest, "select a project")
	}
	upstream, err := newRepository(input.Repository)
	if err != nil {
		return result, err
	}
	if !commitSHA.MatchString(input.Head) {
		return result, refused(refusalInvalidRequest, "a checkout requires its exact head commit")
	}

	links, err := c.store.reviewLinks(ctx, project)
	if err != nil {
		return result, err
	}
	pulls := make(map[wire.IssueInput]wire.PullRequest)
	for _, link := range links.Links {
		if link.Revision != "" && !strings.HasSuffix(link.Revision, ":"+input.Head) {
			continue
		}
		pull, read := pulls[link.IssueInput]
		if !read {
			pull, err = c.getPull(ctx, link.IssueInput)
			if err != nil {
				if code, _ := classify(err); code != refusalNotFound {
					return wire.CheckoutReviewResult{}, err
				}
			}
			pulls[link.IssueInput] = pull
		}
		if pull.Head.Repository == nil || *pull.Head.Repository != upstream.String() ||
			pull.Head.Ref != input.Branch || pull.Head.SHA != input.Head ||
			(link.Revision != "" && link.Revision != pull.Base.SHA+":"+pull.Head.SHA) {
			continue
		}
		if result.Review != nil && result.Review.IssueInput != link.IssueInput {
			return wire.CheckoutReviewResult{}, nil
		}
		result.Review = &wire.CheckoutReview{IssueInput: link.IssueInput, Title: pull.Title}
	}
	return result, nil
}

func (s *store) prepareReviewLinks(ctx context.Context, _ *sdk.ServerSession, input wire.ProjectReviewChange) (pluginstorage.CommandPlan[wire.ProjectReviewLinks], error) {
	var empty pluginstorage.CommandPlan[wire.ProjectReviewLinks]
	invocation, err := pluginmcp.InvocationFromContext(ctx)
	if err != nil {
		return empty, err
	}
	if invocation.Origin != extension.Human {
		return empty, refused(refusalNotAllowed, "a person must manage saved pull requests")
	}
	project, err := identity.ParseProject(input.ProjectID)
	if err != nil {
		return empty, refused(refusalInvalidRequest, "select a project")
	}
	current, err := s.reviewLinks(ctx, project)
	if err != nil {
		return empty, err
	}
	if input.Revision != current.Revision {
		return empty, refused(refusalConflict, "saved pull requests changed since they were opened")
	}
	links := make([]wire.ReviewWorkInput, 0, len(input.Links))
	seen := make(map[wire.ReviewWorkInput]bool, len(input.Links))
	for _, link := range input.Links {
		repository, err := newRepository(link.Repository)
		if err != nil {
			return empty, err
		}
		link.Repository = repository.String()
		if link.Revision != "" {
			link.Revision = strings.ToLower(link.Revision)
			base, head, found := strings.Cut(link.Revision, ":")
			if !found || !commitSHA.MatchString(base) || !commitSHA.MatchString(head) {
				return empty, refused(refusalInvalidRequest, "a pull request revision requires its base and head commits")
			}
		}
		if seen[link] {
			return empty, refused(refusalInvalidRequest, "a pull request link is listed more than once")
		}
		seen[link] = true
		links = append(links, link)
	}
	raw, err := json.Marshal(links)
	if err != nil {
		return empty, err
	}
	result := wire.ProjectReviewLinks{Revision: current.Revision + 1, Links: links}
	return pluginstorage.NewCommandPlan(result, func(ctx context.Context) error {
		_, err := s.db.Executor(ctx).ExecContext(ctx, `INSERT INTO project_review_links(project_id,revision,links)
			VALUES(?,?,?) ON CONFLICT(project_id) DO UPDATE SET revision=excluded.revision,links=excluded.links`,
			project, result.Revision, string(raw))
		return err
	})
}
