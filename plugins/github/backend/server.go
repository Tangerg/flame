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

func registerRead[P, R any](backend *pluginmcp.Backend, tools *[]tool.Tool, method *pluginmcp.Method[P, R], name string, call func(context.Context, P) (R, error)) error {
	modelTool, err := toolQuery(name, method.Descriptor().Description, call)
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
	server := sdk.NewServer(&sdk.Implementation{Name: "flame.github", Version: "1.0.0"}, nil)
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
		registerRead(backend, &tools, contracts.ReviewWork, "review_work", connector.readReviewWork),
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
		registerRead(backend, &tools, contracts.List, "list_issues", connector.listIssues),
		registerRead(backend, &tools, contracts.Issue, "get_issue", connector.getIssue),
		registerRead(backend, &tools, contracts.File, "read_file", connector.readFile),
		registerRead(backend, &tools, contracts.Pulls, "list_pull_requests", connector.listPulls),
		registerRead(backend, &tools, contracts.Pull, "get_pull_request", connector.getPull),
		registerRead(backend, &tools, contracts.PullFiles, "list_pull_request_files", connector.listPullFiles),
		registerRead(backend, &tools, contracts.Comments, "list_issue_comments", connector.listComments),
		registerRead(backend, &tools, contracts.Reviews, "list_pull_request_reviews", connector.listReviews),
		registerRead(backend, &tools, contracts.ReviewComments, "list_pull_request_comments", connector.listReviewComments),
		registerRead(backend, &tools, contracts.Checks, "list_check_runs", connector.listChecks),
		registerRead(backend, &tools, contracts.Annotations, "list_check_annotations", connector.listAnnotations),
		registerRead(backend, &tools, contracts.Statuses, "list_commit_statuses", connector.listStatuses),
		registerWrite(backend, &tools, receipts, connector, contracts.CreateIssue, "create_issue", connector.createIssue),
		registerWrite(backend, &tools, receipts, connector, contracts.UpdateIssue, "update_issue", connector.updateIssue),
		registerWrite(backend, &tools, receipts, connector, contracts.CreateComment, "create_issue_comment", connector.createComment),
		registerWrite(backend, &tools, receipts, connector, contracts.UpdateComment, "update_issue_comment", connector.updateComment),
		registerWrite(backend, &tools, receipts, connector, contracts.DeleteComment, "delete_issue_comment", connector.deleteComment),
		registerWrite(backend, &tools, receipts, connector, contracts.CreatePull, "create_pull_request", connector.createPull),
		registerWrite(backend, &tools, receipts, connector, contracts.SubmitReview, "submit_pull_request_review", connector.submitReview),
		registerWrite(backend, &tools, receipts, connector, contracts.MergePull, "merge_pull_request", connector.mergePull),
		registerWrite(backend, &tools, receipts, connector, contracts.CreateReviewComment, "create_pull_request_comment", connector.createReviewComment),
		registerWrite(backend, &tools, receipts, connector, contracts.ReplyReviewComment, "reply_pull_request_comment", connector.replyReviewComment),
		registerWrite(backend, &tools, receipts, connector, contracts.UpdateReviewComment, "update_pull_request_comment", connector.updateReviewComment),
		registerWrite(backend, &tools, receipts, connector, contracts.DeleteReviewComment, "delete_pull_request_comment", connector.deleteReviewComment),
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
