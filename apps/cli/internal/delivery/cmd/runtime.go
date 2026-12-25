package cmd

import (
	"context"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/spf13/cobra"
)

type RuntimeProfile interface {
	Discovery() protocol.DiscoverResponse
	SupportsFeature(string) bool
}

type Runtime interface {
	CommandStore() (*workbench.Store, error)
	GetCommand(context.Context, protocol.GetCommandRequest) (protocol.CommandLookup, error)
	RetireCommand(context.Context, protocol.RetireCommandRequest, authoring.CommandID) (*protocol.Retirement, error)
	PrepareStart(context.Context, authoring.RunStartParameters) (protocol.StartTarget, error)
	StartRun(context.Context, authoring.StartRun) (protocol.Started, error)
	RespondRun(context.Context, conversation.RespondRun) (protocol.Responded, error)
	ObserveSession(context.Context, string) (conversation.Observation, error)
	RuntimeProfile
	pluginRuntime
	Resolve(context.Context, string) (workspace.Workspace, error)
	CaptureAttachments(context.Context, authoring.Message) ([]protocol.InputBlock, error)
	ListSessions(context.Context, conversation.SessionQuery) (conversation.SessionPage, error)
	GetSession(context.Context, string) (conversation.SessionSnapshot, error)
	ReadSessionTranscript(context.Context, string) (conversation.SessionSnapshot, error)
	CreateSession(context.Context, string) (conversation.Session, error)
	SetSessionDefaults(context.Context, protocol.SetSessionDefaultsRequest) (conversation.Session, error)
	SetFavorite(ctx context.Context, sessionID, version string, favorite bool) (conversation.Session, error)
	AcknowledgeEffects(context.Context, conversation.Session) (conversation.Session, error)
	UpdateSession(context.Context, conversation.UpdateSession) (conversation.Session, error)
	PreviewFork(context.Context, conversation.ForkSession) (protocol.Preview, error)
	ForkSession(context.Context, protocol.Preview, authoring.CommandID, mutation.Delivery) (conversation.Session, error)
	DeleteSession(context.Context, conversation.DeleteSession, mutation.Delivery) error
	GetRun(context.Context, protocol.GetRunRequest) (*protocol.RunDetail, error)
	ListRuns(context.Context, conversation.RunQuery) (conversation.RunPage, error)
	CancelRun(context.Context, conversation.CancelRun) (protocol.Cancellation, error)
	ListRules(context.Context, string) (protocol.RuleSet, error)
	RemoveRule(context.Context, protocol.RemoveRuleRequest) error
	GetApprovalMode(context.Context) (protocol.Policy, error)
	GetSessionApprovalMode(context.Context, string) (protocol.EffectiveMode, error)
	SetApprovalMode(context.Context, protocol.SetApprovalModeRequest) (protocol.Policy, error)
	SetPlanMode(context.Context, protocol.SetPlanModeRequest) (protocol.EffectiveMode, error)
}

func newRuntimeCommand(provider runtimeProvider) *cobra.Command {
	command := &cobra.Command{
		Use:   "runtime",
		Short: "Inspect the connected runtime",
	}
	command.AddCommand(newRuntimeInfoCommand(provider))
	return command
}

func newRuntimeInfoCommand(provider runtimeProvider) *cobra.Command {
	var asJSON bool
	command := &cobra.Command{
		Use:   "info",
		Short: "Show discovery identity, capabilities, and hard limits",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			profile, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSONLine(cmd.OutOrStdout(), profile.Discovery())
			}
			return writeRuntimeProfile(cmd.OutOrStdout(), profile)
		},
	}
	command.Flags().BoolVar(&asJSON, jsonFlag, false, "Write the complete profile as JSON")
	return command
}

func writeRuntimeProfile(output io.Writer, profile RuntimeProfile) error {
	writer := tabwriter.NewWriter(output, 0, 0, 2, ' ', 0)
	discovery := profile.Discovery()
	limits := discovery.Limits
	rows := [][2]string{
		{"runtime", "flame " + discovery.Build}, {"protocol", discovery.Revision},
		{"caller", string(discovery.Actor.Kind) + " " + discovery.Actor.ID},
		{"store", discovery.Store.ID}, {"generation", discovery.Store.Generation},
		{"workspace access", string(discovery.WorkspaceAccess.Mode)},
		{"default workspace", discovery.WorkspaceAccess.DefaultWorkspaceID},
		{"methods", joinRuntimeCatalog(discovery.Methods)},
		{"features", joinRuntimeCatalog(discovery.Features)},
		{"command replay retention", (time.Duration(limits.ReceiptMs) * time.Millisecond).String()},
		{"page size", fmt.Sprint(limits.PageSize)},
		{"stream limit", fmt.Sprint(limits.MaxStreams)},
	}
	for _, row := range rows {
		if _, err := fmt.Fprintf(writer, "%s\t%s\n", row[0], row[1]); err != nil {
			return err
		}
	}
	return writer.Flush()
}

func joinRuntimeCatalog[String ~string](values []String) string {
	items := make([]string, len(values))
	for index, value := range values {
		items[index] = string(value)
	}
	return strings.Join(items, ", ")
}
