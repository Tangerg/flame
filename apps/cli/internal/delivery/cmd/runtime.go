package cmd

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/spf13/cobra"
)

type RuntimeProfile interface {
	IdempotencyLimits() protocol.IdempotencyLimits
	Discovery() protocol.DiscoverResponse
	ClientCapabilities() *protocol.ClientCapabilities
	SupportsFeature(string) bool
}

type Runtime interface {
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
	UpdateSession(context.Context, conversation.UpdateSession) (conversation.Session, error)
	ForkSession(context.Context, conversation.ForkSession, authoring.CommandID) (conversation.Session, error)
	DeleteSession(context.Context, conversation.DeleteSession) error
	GetRun(context.Context, protocol.GetRunRequest) (*protocol.RunDetail, error)
	GetRunAcceptance(context.Context, protocol.GetRunAcceptanceRequest) (protocol.RunAcceptance, error)
	ListRuns(context.Context, conversation.RunQuery) (conversation.RunPage, error)
	StartRun(context.Context, authoring.StartRun) (conversation.SegmentStream, error)
	ResumeRun(context.Context, conversation.ResumeRun) (conversation.SegmentStream, error)
	SubscribeRun(context.Context, conversation.SubscribeRun) (conversation.SegmentStream, error)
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
				return writeJSONLine(cmd.OutOrStdout(), struct {
					Discovery          protocol.DiscoverResponse    `json:"discovery"`
					ClientCapabilities *protocol.ClientCapabilities `json:"clientCapabilities,omitzero"`
				}{profile.Discovery(), profile.ClientCapabilities()})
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
	capabilities := discovery.ServerCapabilities
	client := profile.ClientCapabilities()
	rows := [][2]string{
		{"runtime", discovery.ServerInfo.Name + " " + discovery.ServerInfo.Version},
		{"protocol", discovery.Revision},
		{"default workspace", discovery.ServerInfo.DefaultWorkspace.Path},
		{"home", discovery.ServerInfo.Home},
		{"run events", joinRuntimeCatalog(capabilities.RunEvents)},
		{"runtime topics", joinRuntimeCatalog(capabilities.RuntimeTopics)},
		{"streaming methods", joinRuntimeCatalog(capabilities.StreamingMethods)},
	}
	for _, name := range slices.Sorted(maps.Keys(capabilities.Features)) {
		feature := capabilities.Features[name]
		var flags []string
		if feature.Enabled {
			flags = append(flags, "enabled")
		} else {
			flags = append(flags, "disabled")
		}
		if feature.ClientOptIn {
			if client != nil && client.Features[name].Enabled {
				flags = append(flags, "client opt-in requested")
			} else {
				flags = append(flags, "client opt-in declined")
			}
		}
		if feature.RequiredByRun {
			flags = append(flags, "run protocol")
		}
		if profile.SupportsFeature(name) {
			flags = append(flags, "available")
		}
		rows = append(rows, [2]string{"feature " + name, strings.Join(flags, format.Separator)})
	}
	limits := capabilities.Limits
	rows = append(rows,
		[2]string{"run concurrency", formatRunConcurrency(limits.MaxConcurrentRuns)},
		[2]string{"command replay retention", (time.Duration(limits.ReceiptMs) * time.Millisecond).String()},
		[2]string{"run replay", fmt.Sprintf("%d events · %d bytes · %s", limits.RunReplay.MaxEvents, limits.RunReplay.MaxBytes, limits.RunReplay.Scope)},
		[2]string{"MCP auth retention", fmt.Sprintf("%d seconds", limits.MCPAuthorizationAttempts.RetentionSeconds)},
		[2]string{"runtime subscription", fmt.Sprintf("%d topics · %d watches", limits.RuntimeSubscription.MaxTopics, limits.RuntimeSubscription.MaxWatches)},
	)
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

func formatRunConcurrency(maximum *int) string {
	if maximum == nil {
		return "unbounded"
	}
	return fmt.Sprintf("at most %d runs", *maximum)
}
