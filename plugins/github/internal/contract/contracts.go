package contract

//go:generate sh -c "go run github.com/Tangerg/flame/plugins/github/backend/cmd/contracts | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"

import (
	published "github.com/Tangerg/flame/plugins/github/contracts"
	"github.com/Tangerg/flame/plugins/github/internal/wire"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

type Contracts struct {
	Capability            *plugincontract.Capability
	TeamBoard             frame.TypedMethod[wire.TeamProject, wire.TeamBoard]
	TeamGrant             frame.TypedMethod[wire.TeamGrantInput, wire.TeamGrant]
	TeamRevoke            frame.TypedMethod[wire.TeamGrantRef, wire.TeamGrant]
	TeamInvite            frame.TypedMethod[wire.TeamGrantRef, wire.TeamInvite]
	IssueDeliveries       frame.TypedMethod[wire.IssueDeliveriesInput, wire.IssueDeliveryPage]
	PublishIssueDelivery  frame.TypedMethod[wire.PublishIssueDeliveryInput, wire.IssueDeliveryReceipt]
	ReviewWork            frame.TypedMethod[wire.ReviewWorkInput, wire.ReviewWork]
	ProjectReviewLinks    frame.TypedMethod[wire.ProjectReviewTarget, wire.ProjectReviewLinks]
	CheckoutReview        frame.TypedMethod[wire.CheckoutReviewInput, wire.CheckoutReviewResult]
	SetProjectReviewLinks frame.TypedMethod[wire.ProjectReviewChange, wire.ProjectReviewLinks]
	UpdateReviewWork      frame.TypedMethod[wire.ReviewWorkChange, wire.ReviewWork]
	List                  frame.TypedMethod[wire.ListInput, wire.IssuePage]
	Issue                 frame.TypedMethod[wire.IssueInput, wire.Issue]
	File                  frame.TypedMethod[wire.FileInput, wire.File]
	Pulls                 frame.TypedMethod[wire.PullListInput, wire.PullPage]
	Pull                  frame.TypedMethod[wire.IssueInput, wire.PullRequest]
	PullFiles             frame.TypedMethod[wire.ThreadInput, wire.FilePage]
	Comments              frame.TypedMethod[wire.ThreadInput, wire.CommentPage]
	Reviews               frame.TypedMethod[wire.ThreadInput, wire.ReviewPage]
	ReviewComments        frame.TypedMethod[wire.ThreadInput, wire.ReviewCommentPage]
	Checks                frame.TypedMethod[wire.CommitInput, wire.CheckPage]
	Annotations           frame.TypedMethod[wire.CheckInput, wire.AnnotationPage]
	Statuses              frame.TypedMethod[wire.CommitInput, wire.StatusPage]
	CreateIssue           frame.TypedMethod[wire.CreateIssueInput, wire.Issue]
	UpdateIssue           frame.TypedMethod[wire.UpdateIssueInput, wire.Issue]
	CreateComment         frame.TypedMethod[wire.CreateCommentInput, wire.Comment]
	UpdateComment         frame.TypedMethod[wire.UpdateCommentInput, wire.Comment]
	DeleteComment         frame.TypedMethod[wire.CommentInput, wire.DeletedComment]
	CreatePull            frame.TypedMethod[wire.CreatePullInput, wire.PullRequest]
	SubmitReview          frame.TypedMethod[wire.SubmitReviewInput, wire.Review]
	MergePull             frame.TypedMethod[wire.MergePullInput, wire.MergeResult]
	CreateReviewComment   frame.TypedMethod[wire.CreateReviewCommentInput, wire.ReviewComment]
	ReplyReviewComment    frame.TypedMethod[wire.ReplyReviewCommentInput, wire.ReviewComment]
	UpdateReviewComment   frame.TypedMethod[wire.UpdateCommentInput, wire.ReviewComment]
	DeleteReviewComment   frame.TypedMethod[wire.CommentInput, wire.DeletedComment]
}

func NewContracts() (Contracts, error) {
	capability, err := plugincontract.ParseCapability([]byte(published.CapabilityJSON))
	if err != nil {
		return Contracts{}, err
	}
	methods := plugincontract.NewMethodSet(capability)
	c := Contracts{
		Capability:            capability,
		TeamBoard:             plugincontract.Bind[wire.TeamProject, wire.TeamBoard](methods, published.TeamBoardV1Method),
		TeamGrant:             plugincontract.Bind[wire.TeamGrantInput, wire.TeamGrant](methods, published.TeamGrantV1Method),
		TeamRevoke:            plugincontract.Bind[wire.TeamGrantRef, wire.TeamGrant](methods, published.TeamRevokeV1Method),
		TeamInvite:            plugincontract.Bind[wire.TeamGrantRef, wire.TeamInvite](methods, published.TeamInviteV1Method),
		IssueDeliveries:       plugincontract.Bind[wire.IssueDeliveriesInput, wire.IssueDeliveryPage](methods, published.IssueDeliveriesV1Method),
		PublishIssueDelivery:  plugincontract.Bind[wire.PublishIssueDeliveryInput, wire.IssueDeliveryReceipt](methods, published.PublishIssueDeliveryV1Method),
		ReviewWork:            plugincontract.Bind[wire.ReviewWorkInput, wire.ReviewWork](methods, published.ReviewWorkV1Method),
		ProjectReviewLinks:    plugincontract.Bind[wire.ProjectReviewTarget, wire.ProjectReviewLinks](methods, published.ProjectReviewLinksV1Method),
		CheckoutReview:        plugincontract.Bind[wire.CheckoutReviewInput, wire.CheckoutReviewResult](methods, published.CheckoutReviewV1Method),
		SetProjectReviewLinks: plugincontract.Bind[wire.ProjectReviewChange, wire.ProjectReviewLinks](methods, published.SetProjectReviewLinksV1Method),
		UpdateReviewWork:      plugincontract.Bind[wire.ReviewWorkChange, wire.ReviewWork](methods, published.UpdateReviewWorkV1Method),
		List:                  plugincontract.Bind[wire.ListInput, wire.IssuePage](methods, published.ListIssuesV1Method),
		Issue:                 plugincontract.Bind[wire.IssueInput, wire.Issue](methods, published.GetIssueV1Method),
		File:                  plugincontract.Bind[wire.FileInput, wire.File](methods, published.ReadFileV1Method),
		Pulls:                 plugincontract.Bind[wire.PullListInput, wire.PullPage](methods, published.ListPullRequestsV1Method),
		Pull:                  plugincontract.Bind[wire.IssueInput, wire.PullRequest](methods, published.GetPullRequestV1Method),
		PullFiles:             plugincontract.Bind[wire.ThreadInput, wire.FilePage](methods, published.ListPullRequestFilesV1Method),
		Comments:              plugincontract.Bind[wire.ThreadInput, wire.CommentPage](methods, published.ListIssueCommentsV1Method),
		Reviews:               plugincontract.Bind[wire.ThreadInput, wire.ReviewPage](methods, published.ListPullRequestReviewsV1Method),
		ReviewComments:        plugincontract.Bind[wire.ThreadInput, wire.ReviewCommentPage](methods, published.ListPullRequestCommentsV1Method),
		Checks:                plugincontract.Bind[wire.CommitInput, wire.CheckPage](methods, published.ListCheckRunsV1Method),
		Annotations:           plugincontract.Bind[wire.CheckInput, wire.AnnotationPage](methods, published.ListCheckAnnotationsV1Method),
		Statuses:              plugincontract.Bind[wire.CommitInput, wire.StatusPage](methods, published.ListCommitStatusesV1Method),
		CreateIssue:           plugincontract.Bind[wire.CreateIssueInput, wire.Issue](methods, published.CreateIssueV1Method),
		UpdateIssue:           plugincontract.Bind[wire.UpdateIssueInput, wire.Issue](methods, published.UpdateIssueV1Method),
		CreateComment:         plugincontract.Bind[wire.CreateCommentInput, wire.Comment](methods, published.CreateIssueCommentV1Method),
		UpdateComment:         plugincontract.Bind[wire.UpdateCommentInput, wire.Comment](methods, published.UpdateIssueCommentV1Method),
		DeleteComment:         plugincontract.Bind[wire.CommentInput, wire.DeletedComment](methods, published.DeleteIssueCommentV1Method),
		CreatePull:            plugincontract.Bind[wire.CreatePullInput, wire.PullRequest](methods, published.CreatePullRequestV1Method),
		SubmitReview:          plugincontract.Bind[wire.SubmitReviewInput, wire.Review](methods, published.SubmitPullRequestReviewV1Method),
		MergePull:             plugincontract.Bind[wire.MergePullInput, wire.MergeResult](methods, published.MergePullRequestV1Method),
		CreateReviewComment:   plugincontract.Bind[wire.CreateReviewCommentInput, wire.ReviewComment](methods, published.CreatePullRequestCommentV1Method),
		ReplyReviewComment:    plugincontract.Bind[wire.ReplyReviewCommentInput, wire.ReviewComment](methods, published.ReplyPullRequestCommentV1Method),
		UpdateReviewComment:   plugincontract.Bind[wire.UpdateCommentInput, wire.ReviewComment](methods, published.UpdatePullRequestCommentV1Method),
		DeleteReviewComment:   plugincontract.Bind[wire.CommentInput, wire.DeletedComment](methods, published.DeletePullRequestCommentV1Method),
	}
	if err := methods.Err(); err != nil {
		return Contracts{}, err
	}
	return c, nil
}
