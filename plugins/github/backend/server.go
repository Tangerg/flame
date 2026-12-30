package main

import (
	"context"
	"errors"

	rpc "github.com/Tangerg/flame/plugins/github/internal/contract"
	"github.com/Tangerg/flame/plugins/github/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

const toolSummary = "Read and update GitHub issues, pull requests and reviews, and inspect CI checks and repository files."

const (
	listIssuesDescription = "List issues and pull requests by state, starting with the most recent updates.\n\n" +
		"Pull requests are marked with pull_request. To list only pull requests with their branches, use github_list_pull_requests."

	getIssueDescription = "Find an issue or pull request by number and read its title, body, state, labels and assignees.\n\n" +
		"For branches, commits and merge state use github_get_pull_request; for the discussion use github_list_issue_comments."

	readFileDescription = "Read a text file from a GitHub repository at a branch, tag or commit.\n\n" +
		"Use it for repositories not checked out locally, or for a pull request's files at its head or base SHA; use read for workspace files. Only UTF-8 files up to 1 MiB can be read."

	listPullRequestsDescription = "Find pull requests (PRs) by branch or state, most recently updated first.\n\n" +
		"Filter by base branch, or by head as owner:branch to find a branch's pull request. For merge state and change counts use github_get_pull_request."

	getPullRequestDescription = "Read a pull request's branches, commit SHAs, draft and merge state, and change counts.\n\n" +
		"Use the head SHA to read CI with github_list_check_runs and github_list_commit_statuses, and pass it when you review, comment on or merge. A missing mergeable means GitHub is still computing it; ask again shortly."

	listPullRequestFilesDescription = "List the files changed in a PR, with their status, line counts and diff patches.\n\n" +
		"Binary files and very large diffs have no patch. At most 3000 files are listed, and limit_reached marks the cut. Read whole files with github_read_file at the head or base SHA."

	listIssueCommentsDescription = "List the discussion comments on an issue or pull request, oldest first.\n\n" +
		"Inline code comments come from github_list_pull_request_comments, and review summaries from github_list_pull_request_reviews."

	listPullRequestReviewsDescription = "List PR reviews with each reviewer's decision, reviewed commit and time.\n\n" +
		"Pending and dismissed reviews are included. Their inline comments come from github_list_pull_request_comments."

	listPullRequestCommentsDescription = "List the inline review comments on a pull request's code, oldest first, with their file, line and diff context.\n\n" +
		"A comment without a current line refers to code that has changed since. in_reply_to links a reply to its thread's first comment. Answer a thread with github_reply_pull_request_comment."

	listCheckRunsDescription = "Check CI status and failures for a commit or pull request (PR) by SHA.\n\n" +
		"Get the pull request's head SHA from github_get_pull_request. Inspect the latest runs and their output here. Use github_list_check_annotations for line errors and github_list_commit_statuses for CI reported as commit statuses."

	listCheckAnnotationsDescription = "Inspect CI check annotations for file and line errors, lint warnings and test failures.\n\n" +
		"Use the check run ID from github_list_check_runs. Its annotations_count tells you whether there are annotations."

	listCommitStatusesDescription = "List the commit statuses reported for a commit, such as results from external CI.\n\n" +
		"Some CI reports statuses instead of check runs, so check github_list_check_runs too. Statuses are newest first, and the first one for each context is its current result."

	getReviewWorkDescription = "Read saved PR review findings and checks that may need another look.\n\n" +
		"The user records reviews in the Pull request reviews view; a pull request never inspected there has no revisions. Omit revision for the latest, or pass an id from versions. current_head is the head on GitHub now and may be newer. needs_recheck lists earlier findings to verify against the selected revision."

	createIssueDescription = "Create a new GitHub issue with a title and optional description, labels and assignees.\n\n" +
		"Only create issues the user asked for. GitHub drops labels and assignees the token cannot set, so check the result. If the call fails without a result, look for the issue with github_list_issues before retrying."

	updateIssueDescription = "Close or reopen an issue, or change its title, body, labels or assignees.\n\n" +
		"Only the fields you pass change; labels and assignees replace the whole set. To close as a duplicate, set state to `closed`, state_reason to `duplicate` and duplicate_issue_id to the other issue's id from github_get_issue."

	createIssueCommentDescription = "Post a discussion comment on an issue or pull request.\n\n" +
		"For specific lines use github_create_pull_request_comment; to answer an inline thread use github_reply_pull_request_comment. If the call fails without a result, check github_list_issue_comments before retrying."

	updateIssueCommentDescription = "Replace the text of a discussion comment on an issue or pull request.\n\n" +
		"Get the comment ID from github_list_issue_comments. Edit inline code comments with github_update_pull_request_comment."

	deleteIssueCommentDescription = "Delete a discussion comment from an issue or pull request.\n\n" +
		"Delete only what the user asked to remove; deletion is permanent. Get the comment ID from github_list_issue_comments. Delete inline code comments with github_delete_pull_request_comment."

	createPullRequestDescription = "Open a PR from a branch already on GitHub.\n\n" +
		"This does not commit or push. Only open pull requests the user asked for. If the call fails without a result, look for it with github_list_pull_requests filtered by head before retrying."

	submitPullRequestReviewDescription = "Submit a PR review with a decision and optional inline comments.\n\n" +
		"Approve or request changes only when the user asked. Pass the head SHA you reviewed; the review is refused if newer commits exist. body is required unless event is `APPROVE`. The review is published at once.\n\n" +
		"If the call fails without a result, check github_list_pull_request_reviews before retrying."

	mergePullRequestDescription = "Merge a PR with a merge commit, squash or rebase.\n\n" +
		"Merge only when the user asked. Pass the head SHA you checked; the merge is refused if the head moved. GitHub enforces branch protection, required checks and permissions. Repositories that require a merge queue are not supported."

	createPullRequestCommentDescription = "Post an inline review comment on one or more lines of a pull request diff.\n\n" +
		"Pass the head SHA and a line shown in the diff from github_list_pull_request_files. To post several comments with a decision use github_submit_pull_request_review; to answer a thread use github_reply_pull_request_comment.\n\n" +
		"If the call fails without a result, check github_list_pull_request_comments before retrying."

	replyPullRequestCommentDescription = "Reply to an inline review comment thread on a pull request.\n\n" +
		"Pass the ID of the thread's first comment from github_list_pull_request_comments; replies to replies are not supported. If the call fails without a result, check the comments before retrying."

	updatePullRequestCommentDescription = "Replace the text of an inline review comment on a pull request.\n\n" +
		"Get the comment ID from github_list_pull_request_comments. Edit discussion comments with github_update_issue_comment."

	deletePullRequestCommentDescription = "Delete an inline review comment from a pull request.\n\n" +
		"Delete only what the user asked to remove; deletion is permanent. Get the comment ID from github_list_pull_request_comments. Delete discussion comments with github_delete_issue_comment."
)

func classify(err error) (string, bool) {
	return "invalid_resource", errors.Is(err, errResource)
}

const contribution = "github-operations"

type operations struct {
	implementations []frame.Implementation
	tools           []pluginsdk.Tool
	failures        []error
}

func (o *operations) add(implementation frame.Implementation, err error) {
	o.implementations = append(o.implementations, implementation)
	o.failures = append(o.failures, err)
}

func classified[P, R any](call func(context.Context, P) (R, error)) func(context.Context, P) (R, error) {
	return func(ctx context.Context, input P) (R, error) {
		result, err := call(ctx, input)
		return result, pluginsdk.Refuse(err, classify)
	}
}

func implementQuery[P, R any](method frame.TypedMethod[P, R], call func(context.Context, P) (R, error)) (frame.Implementation, error) {
	return method.ImplementQuery(classified(call))
}

func addRead[P, R any](o *operations, method frame.TypedMethod[P, R], config pluginsdk.ToolConfig, call func(context.Context, P) (R, error)) {
	modelTool, err := pluginsdk.NewQueryTool(config, classified(call))
	o.tools = append(o.tools, modelTool)
	o.failures = append(o.failures, err)
	o.add(implementQuery(method, call))
}

func requirePerson(ctx context.Context, message string) error {
	invocation, found := framecall.InvocationFrom(ctx)
	if !found || invocation.Origin != extension.Human {
		return refused(refusalNotAllowed, message)
	}
	return nil
}

func newUnit(open func(context.Context, backend.Setup) (*connector, error)) (backend.Unit, error) {
	contracts, err := rpc.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{contribution: contracts.Capability},
		Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
			c, err := open(ctx, setup)
			if err != nil {
				return backend.Prepared{}, err
			}
			return c.prepare(setup, contracts)
		},
	}, nil
}

func (c *connector) prepare(setup backend.Setup, contracts rpc.Contracts) (backend.Prepared, error) {
	o := &operations{}
	addRead(o, contracts.ReviewWork, pluginsdk.ToolConfig{Name: "github_get_review_work", Title: "Read saved review findings", Description: getReviewWorkDescription}, c.readReviewWork)
	o.add(implementQuery(contracts.ProjectReviewLinks, func(ctx context.Context, input wire.ProjectReviewTarget) (wire.ProjectReviewLinks, error) {
		project, err := identity.ParseProject(input.ProjectID)
		if err != nil {
			return wire.ProjectReviewLinks{}, refused(refusalInvalidRequest, "select a project")
		}
		return c.store.reviewLinks(ctx, project)
	}))
	o.add(pluginstorage.CommandImplementation(c.store.db, contracts.SetProjectReviewLinks, classify, c.store.prepareReviewLinks))
	o.add(implementQuery(contracts.CheckoutReview, c.checkoutReview))
	o.add(contracts.UpdateReviewWork.ImplementInvocation(c.changeReviewWork))
	addRead(o, contracts.List, pluginsdk.ToolConfig{Name: "github_list_issues", Title: "List GitHub issues", Description: listIssuesDescription}, c.listIssues)
	addRead(o, contracts.Issue, pluginsdk.ToolConfig{Name: "github_get_issue", Title: "Read a GitHub issue", Description: getIssueDescription}, c.getIssue)
	addRead(o, contracts.File, pluginsdk.ToolConfig{Name: "github_read_file", Title: "Read a repository file", Description: readFileDescription}, c.readFile)
	addRead(o, contracts.Pulls, pluginsdk.ToolConfig{Name: "github_list_pull_requests", Title: "List pull requests", Description: listPullRequestsDescription}, c.listPulls)
	addRead(o, contracts.Pull, pluginsdk.ToolConfig{Name: "github_get_pull_request", Title: "Read a PR by number", Description: getPullRequestDescription}, c.getPull)
	addRead(o, contracts.PullFiles, pluginsdk.ToolConfig{Name: "github_list_pull_request_files", Title: "List changed files", Description: listPullRequestFilesDescription}, c.listPullFiles)
	addRead(o, contracts.Comments, pluginsdk.ToolConfig{Name: "github_list_issue_comments", Title: "List conversation comments", Description: listIssueCommentsDescription}, c.listComments)
	addRead(o, contracts.Reviews, pluginsdk.ToolConfig{Name: "github_list_pull_request_reviews", Title: "List pull request reviews", Description: listPullRequestReviewsDescription}, c.listReviews)
	addRead(o, contracts.ReviewComments, pluginsdk.ToolConfig{Name: "github_list_pull_request_comments", Title: "List inline review comments", Description: listPullRequestCommentsDescription}, c.listReviewComments)
	addRead(o, contracts.Checks, pluginsdk.ToolConfig{Name: "github_list_check_runs", Title: "List CI checks", Description: listCheckRunsDescription}, c.listChecks)
	addRead(o, contracts.Annotations, pluginsdk.ToolConfig{Name: "github_list_check_annotations", Title: "List check annotations", Description: listCheckAnnotationsDescription}, c.listAnnotations)
	addRead(o, contracts.Statuses, pluginsdk.ToolConfig{Name: "github_list_commit_statuses", Title: "List commit statuses", Description: listCommitStatusesDescription}, c.listStatuses)
	addWrite(o, c, contracts.CreateIssue, pluginsdk.ToolConfig{Name: "github_create_issue", Title: "Create a GitHub issue", Description: createIssueDescription}, c.createIssue)
	addWrite(o, c, contracts.UpdateIssue, pluginsdk.ToolConfig{Name: "github_update_issue", Title: "Update a GitHub issue", Description: updateIssueDescription}, c.updateIssue)
	addWrite(o, c, contracts.CreateComment, pluginsdk.ToolConfig{Name: "github_create_issue_comment", Title: "Post a conversation comment", Description: createIssueCommentDescription}, c.createComment)
	addWrite(o, c, contracts.UpdateComment, pluginsdk.ToolConfig{Name: "github_update_issue_comment", Title: "Edit a conversation comment", Description: updateIssueCommentDescription}, c.updateComment)
	addWrite(o, c, contracts.DeleteComment, pluginsdk.ToolConfig{Name: "github_delete_issue_comment", Title: "Delete a conversation comment", Description: deleteIssueCommentDescription}, c.deleteComment)
	addWrite(o, c, contracts.CreatePull, pluginsdk.ToolConfig{Name: "github_create_pull_request", Title: "Create a pull request", Description: createPullRequestDescription}, c.createPull)
	addWrite(o, c, contracts.SubmitReview, pluginsdk.ToolConfig{Name: "github_submit_pull_request_review", Title: "Submit a pull request review", Description: submitPullRequestReviewDescription}, c.submitReview)
	addWrite(o, c, contracts.MergePull, pluginsdk.ToolConfig{Name: "github_merge_pull_request", Title: "Merge a pull request", Description: mergePullRequestDescription}, c.mergePull)
	addWrite(o, c, contracts.CreateReviewComment, pluginsdk.ToolConfig{Name: "github_create_pull_request_comment", Title: "Post an inline review comment", Description: createPullRequestCommentDescription}, c.createReviewComment)
	addWrite(o, c, contracts.ReplyReviewComment, pluginsdk.ToolConfig{Name: "github_reply_pull_request_comment", Title: "Reply to an inline review comment", Description: replyPullRequestCommentDescription}, c.replyReviewComment)
	addWrite(o, c, contracts.UpdateReviewComment, pluginsdk.ToolConfig{Name: "github_update_pull_request_comment", Title: "Edit an inline review comment", Description: updatePullRequestCommentDescription}, c.updateReviewComment)
	addWrite(o, c, contracts.DeleteReviewComment, pluginsdk.ToolConfig{Name: "github_delete_pull_request_comment", Title: "Delete an inline review comment", Description: deletePullRequestCommentDescription}, c.deleteReviewComment)
	if err := errors.Join(o.failures...); err != nil {
		return backend.Prepared{}, err
	}
	return backend.Prepared{
		Contributions: map[string][]frame.Implementation{contribution: o.implementations},
		ToolSummary:   toolSummary,
		Tools:         o.tools,
		Receipts:      pluginstorage.Receipts(c.store.db),
		Activate: func(context.Context) error {
			if setup.Runtime == nil {
				return nil
			}
			source := setup.Source(contribution, contracts.Capability)
			return c.startReviewFollow(setup, reviewPollInterval, func(ctx context.Context) error { return setup.Announce(ctx, source) })
		},
	}, nil
}
