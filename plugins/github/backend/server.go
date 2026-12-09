package main

import (
	"context"
	"errors"
	"io"

	rpc "github.com/Tangerg/flame/plugins/github/internal/contract"
	"github.com/Tangerg/flame/plugins/github/internal/wire"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	sdk "github.com/Tangerg/go-sdk/mcp"

	"github.com/Tangerg/scope/core/tool"
)

const serverInstructions = "Read and update GitHub issues, pull requests and reviews, and inspect CI checks and repository files."

const (
	listIssuesDescription = "List a repository's issues and pull requests, most recently updated first.\n\n" +
		"GitHub treats pull requests as issues, so both appear here, with pullRequest set on pull requests. Use github_list_pull_requests to list only pull requests with their branches."

	getIssueDescription = "Get an issue or pull request by number, with its title, body, state, labels and assignees.\n\n" +
		"Use github_get_pull_request for a pull request's branches, commits and merge state, and github_list_issue_comments for the discussion."

	readFileDescription = "Read a text file from a GitHub repository at a branch, tag or commit.\n\n" +
		"Use it for repositories that are not checked out locally, or to read a pull request's files at the head or base SHA from github_get_pull_request; use read for files in the workspace. Only UTF-8 files up to 1 MiB can be read, and directories and binary files are refused."

	listPullRequestsDescription = "List a repository's pull requests with their head and base branches, most recently updated first.\n\n" +
		"Filter by base branch, or by head as owner:branch to find the pull request for a branch. Use github_get_pull_request for merge state and change counts."

	getPullRequestDescription = "Get a pull request's branches, head and base SHAs, draft and merge state, and change counts.\n\n" +
		"Use the head SHA to read CI results with github_list_check_runs and github_list_commit_statuses, and pass it when you review, comment on or merge the pull request. When mergeable is missing, GitHub has not finished computing it; ask again shortly."

	listPullRequestFilesDescription = "List the files a pull request changes, with their status, line counts and diff patches.\n\n" +
		"A file without a patch still changed; GitHub omits patches for binary files and very large diffs. Only the first 3000 files are available, and limitReached means the list stops there. Read whole files with github_read_file at the pull request's head or base SHA."

	listIssueCommentsDescription = "List the discussion comments on an issue or pull request, oldest first.\n\n" +
		"Inline comments on pull request code come from github_list_pull_request_comments, and review summaries from github_list_pull_request_reviews."

	listPullRequestReviewsDescription = "List the reviews on a pull request with each reviewer's decision, reviewed commit and submission time.\n\n" +
		"Pending and dismissed reviews are included. The inline comments left in reviews come from github_list_pull_request_comments."

	listPullRequestCommentsDescription = "List the inline review comments on a pull request's code, oldest first, with their file, line and diff context.\n\n" +
		"A comment without a current line refers to code that has changed since. inReplyTo links a reply to the first comment of its thread. Answer a thread with github_reply_pull_request_comment; the general discussion comes from github_list_issue_comments."

	listCheckRunsDescription = "List the latest check runs for a commit with their status, conclusion and output.\n\n" +
		"Pass the pull request's head SHA from github_get_pull_request to see CI for that revision. Use github_list_check_annotations for the file and line errors of a check run, and github_list_commit_statuses for CI services that report commit statuses instead of check runs."

	listCheckAnnotationsDescription = "List the file and line annotations of a check run, such as compiler errors, lint warnings and test failures.\n\n" +
		"Get the check run ID from github_list_check_runs, whose annotationsCount shows whether a run has any."

	listCommitStatusesDescription = "List the commit statuses reported for a commit, such as results from external CI services.\n\n" +
		"Some CI services report statuses instead of check runs, so look at github_list_check_runs too. Pass the pull request's head SHA from github_get_pull_request to see results for that revision. Statuses are newest first, and the first one for each context is its current result."

	getReviewWorkDescription = "Get the review work saved for a pull request: inspected revisions, their checks, findings and findings to recheck.\n\n" +
		"The user inspects pull requests and records findings in the Pull request reviews view, so a pull request never inspected there has no revisions. Omit revision for the latest inspected revision, or pass an id from versions. currentHead is the pull request's head on GitHub now and may be newer than the latest inspected revision. needsRecheck lists earlier findings to verify against the selected revision."

	createIssueDescription = "Create an issue in a repository.\n\n" +
		"Only create issues the user asked for. GitHub drops labels and assignees the token is not allowed to set, so check them in the result. If the call fails without a result, look for the issue with github_list_issues before creating it again."

	updateIssueDescription = "Change an issue's title, body, state, labels or assignees.\n\n" +
		"Only the fields you pass change. labels and assignees replace the whole set, so include the existing ones you want to keep. To close an issue as a duplicate, set state to `closed`, stateReason to `duplicate` and duplicateIssueId to the other issue's id from github_get_issue."

	createIssueCommentDescription = "Add a comment to the discussion on an issue or pull request.\n\n" +
		"To comment on specific lines of a pull request, use github_create_pull_request_comment; to answer an inline thread, use github_reply_pull_request_comment. If the call fails without a result, check github_list_issue_comments before posting again."

	updateIssueCommentDescription = "Replace the text of a discussion comment on an issue or pull request.\n\n" +
		"Get the comment ID from github_list_issue_comments. Edit inline code comments with github_update_pull_request_comment."

	deleteIssueCommentDescription = "Delete a discussion comment from an issue or pull request.\n\n" +
		"Only delete comments the user asked to remove; deletion cannot be undone. Get the comment ID from github_list_issue_comments. Delete inline code comments with github_delete_pull_request_comment."

	createPullRequestDescription = "Open a pull request from an existing branch.\n\n" +
		"This does not commit or push: the head branch must already be on GitHub. Only open pull requests the user asked for. If the call fails without a result, look for the pull request with github_list_pull_requests filtered by head before creating it again."

	submitPullRequestReviewDescription = "Submit a pull request review that approves, requests changes or comments, optionally with inline comments.\n\n" +
		"Only approve or request changes when the user asked you to. Pass the head SHA you reviewed from github_get_pull_request; the review is refused if newer commits were pushed since. A body is required unless the event is `APPROVE`. The review is published at once, not left pending.\n\n" +
		"If the call fails without a result, check github_list_pull_request_reviews before submitting again."

	mergePullRequestDescription = "Merge a pull request with a merge commit, squash or rebase.\n\n" +
		"Only merge when the user asked you to. Pass the head SHA you checked from github_get_pull_request; the merge is refused if the head has moved. GitHub enforces branch protection, required checks and permissions. Repositories that require a merge queue cannot be merged with this tool."

	createPullRequestCommentDescription = "Comment on a line or range of lines in a pull request's diff.\n\n" +
		"Pass the pull request's head SHA and a line shown in the diff from github_list_pull_request_files. To post several comments together with a decision, use github_submit_pull_request_review; to answer an existing thread, use github_reply_pull_request_comment.\n\n" +
		"If the call fails without a result, check github_list_pull_request_comments before posting again."

	replyPullRequestCommentDescription = "Reply to an inline review comment thread on a pull request.\n\n" +
		"Pass the ID of the thread's first comment from github_list_pull_request_comments; replying to a reply is not supported. If the call fails without a result, check github_list_pull_request_comments before replying again."

	updatePullRequestCommentDescription = "Replace the text of an inline review comment on a pull request.\n\n" +
		"Get the comment ID from github_list_pull_request_comments. Edit discussion comments with github_update_issue_comment."

	deletePullRequestCommentDescription = "Delete an inline review comment from a pull request.\n\n" +
		"Only delete comments the user asked to remove; deletion cannot be undone. Get the comment ID from github_list_pull_request_comments. Delete discussion comments with github_delete_issue_comment."
)

func classify(err error) (string, bool) {
	if refusal, known := errors.AsType[*framecall.Refusal](err); known {
		return refusal.Code, true
	}
	if errors.Is(err, errResource) {
		return "invalid_resource", true
	}
	return "", false
}

func toolQuery[P, R any](name, description string, call func(context.Context, P) (R, error)) (tool.Tool, error) {
	return tool.NewFunc(tool.FuncConfig{Name: name, Description: description, Effect: tool.EffectSafe}, func(ctx context.Context, input P) (R, error) {
		result, err := call(ctx, input)
		if _, refused := classify(err); err == nil || !refused {
			return result, err
		}
		return result, tool.FailureFromCause(tool.FailureKindRejected, err)
	})
}

func registerRead[P, R any](backend *pluginmcp.Backend, tools *[]tool.Tool, method *pluginmcp.Method[P, R], name, description string, call func(context.Context, P) (R, error)) error {
	modelTool, err := toolQuery(name, description, call)
	if err != nil {
		return err
	}
	if err := method.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[P]) (R, error) {
		return call(ctx, command.Input)
	}); err != nil {
		return err
	}
	*tools = append(*tools, modelTool)
	return nil
}

func newServer(connector *connector) (*sdk.Server, *pluginmcp.Backend, error) {
	if connector == nil {
		return nil, nil, errors.New("github: connector is required")
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		return nil, nil, err
	}
	server := sdk.NewServer(&sdk.Implementation{Name: "flame.github", Version: "1.0.0"}, &sdk.ServerOptions{Instructions: serverInstructions})
	backend, err := pluginmcp.NewBackend(server)
	if err != nil {
		return nil, nil, err
	}
	var tools []tool.Tool
	receipts := make(map[string]toolReceiptReader)
	toolReceipts, err := pluginsdk.ToolReceiptQuery()
	if err != nil {
		return nil, nil, err
	}
	publishIssue := contracts.PublishIssueDelivery.Definition()
	if err := errors.Join(
		contracts.IssueDeliveries.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.IssueDeliveriesInput]) (wire.IssueDeliveryPage, error) {
			return connector.listIssueDeliveries(ctx, command.Input, publishIssue)
		}),
		contracts.PublishIssueDelivery.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.PublishIssueDeliveryInput]) (wire.IssueDeliveryReceipt, error) {
			return connector.publishIssueDelivery(ctx, command, publishIssue)
		}),
		registerTeamQuery(backend, contracts.TeamBoard, connector.projectTeam),
		registerTeamQuery(backend, contracts.TeamInvite, connector.teamInvite),
		registerTeamGrant(backend, connector, contracts.TeamGrant),
		registerTeamRevoke(backend, connector, contracts.TeamRevoke),
		registerRead(backend, &tools, contracts.ReviewWork, "get_review_work", getReviewWorkDescription, connector.readReviewWork),
		contracts.ProjectReviewLinks.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ProjectReviewTarget]) (wire.ProjectReviewLinks, error) {
			project, err := identity.ParseProject(command.Input.ProjectID)
			if err != nil {
				return wire.ProjectReviewLinks{}, refused(refusalInvalidRequest, "select a project")
			}
			return connector.store.reviewLinks(ctx, project)
		}),
		pluginstorage.RegisterCommand(backend, connector.store.db, contracts.SetProjectReviewLinks, classify, connector.store.prepareReviewLinks),
		contracts.CheckoutReview.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.CheckoutReviewInput]) (wire.CheckoutReviewResult, error) {
			return connector.checkoutReview(ctx, command.Input)
		}),
		contracts.UpdateReviewWork.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ReviewWorkChange]) (wire.ReviewWork, error) {
			return connector.changeReviewWork(ctx, command, contracts.UpdateReviewWork.Name())
		}),
		registerRead(backend, &tools, contracts.List, "list_issues", listIssuesDescription, connector.listIssues),
		registerRead(backend, &tools, contracts.Issue, "get_issue", getIssueDescription, connector.getIssue),
		registerRead(backend, &tools, contracts.File, "read_file", readFileDescription, connector.readFile),
		registerRead(backend, &tools, contracts.Pulls, "list_pull_requests", listPullRequestsDescription, connector.listPulls),
		registerRead(backend, &tools, contracts.Pull, "get_pull_request", getPullRequestDescription, connector.getPull),
		registerRead(backend, &tools, contracts.PullFiles, "list_pull_request_files", listPullRequestFilesDescription, connector.listPullFiles),
		registerRead(backend, &tools, contracts.Comments, "list_issue_comments", listIssueCommentsDescription, connector.listComments),
		registerRead(backend, &tools, contracts.Reviews, "list_pull_request_reviews", listPullRequestReviewsDescription, connector.listReviews),
		registerRead(backend, &tools, contracts.ReviewComments, "list_pull_request_comments", listPullRequestCommentsDescription, connector.listReviewComments),
		registerRead(backend, &tools, contracts.Checks, "list_check_runs", listCheckRunsDescription, connector.listChecks),
		registerRead(backend, &tools, contracts.Annotations, "list_check_annotations", listCheckAnnotationsDescription, connector.listAnnotations),
		registerRead(backend, &tools, contracts.Statuses, "list_commit_statuses", listCommitStatusesDescription, connector.listStatuses),
		registerWrite(backend, &tools, receipts, connector, contracts.CreateIssue, "create_issue", createIssueDescription, connector.createIssue),
		registerWrite(backend, &tools, receipts, connector, contracts.UpdateIssue, "update_issue", updateIssueDescription, connector.updateIssue),
		registerWrite(backend, &tools, receipts, connector, contracts.CreateComment, "create_issue_comment", createIssueCommentDescription, connector.createComment),
		registerWrite(backend, &tools, receipts, connector, contracts.UpdateComment, "update_issue_comment", updateIssueCommentDescription, connector.updateComment),
		registerWrite(backend, &tools, receipts, connector, contracts.DeleteComment, "delete_issue_comment", deleteIssueCommentDescription, connector.deleteComment),
		registerWrite(backend, &tools, receipts, connector, contracts.CreatePull, "create_pull_request", createPullRequestDescription, connector.createPull),
		registerWrite(backend, &tools, receipts, connector, contracts.SubmitReview, "submit_pull_request_review", submitPullRequestReviewDescription, connector.submitReview),
		registerWrite(backend, &tools, receipts, connector, contracts.MergePull, "merge_pull_request", mergePullRequestDescription, connector.mergePull),
		registerWrite(backend, &tools, receipts, connector, contracts.CreateReviewComment, "create_pull_request_comment", createPullRequestCommentDescription, connector.createReviewComment),
		registerWrite(backend, &tools, receipts, connector, contracts.ReplyReviewComment, "reply_pull_request_comment", replyPullRequestCommentDescription, connector.replyReviewComment),
		registerWrite(backend, &tools, receipts, connector, contracts.UpdateReviewComment, "update_pull_request_comment", updatePullRequestCommentDescription, connector.updateReviewComment),
		registerWrite(backend, &tools, receipts, connector, contracts.DeleteReviewComment, "delete_pull_request_comment", deletePullRequestCommentDescription, connector.deleteReviewComment),
		pluginstorage.RegisterReceipts(backend, connector.store.db),
		toolReceipts.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[pluginmcp.ReceiptRequest]) (pluginsdk.ToolReceipt, error) {
			read := receipts[command.Input.Method]
			if read == nil {
				return pluginsdk.ToolReceipt{}, nil
			}
			return read(ctx, command.Input)
		}),
		backend.BindCapability("github", contracts.Capability),
		backend.OnSetup(func(ctx context.Context, setup pluginmcp.Setup) (io.Closer, error) {
			return connector.setUpReviewFollow(ctx, setup, publishIssue)
		}),
	); err != nil {
		return nil, nil, err
	}
	if err := pluginsdk.RegisterTools(server, tools...); err != nil {
		return nil, nil, err
	}
	if err := backend.Publish(); err != nil {
		return nil, nil, err
	}
	return server, backend, nil
}
