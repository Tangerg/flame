package cmd

import (
	"context"
	"errors"
	"fmt"
	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/spf13/cobra"
)

func newRunsCommand(provider runtimeProvider) *cobra.Command {
	command := &cobra.Command{
		Use:     "runs",
		Short:   "Inspect and control durable runs",
		Aliases: []string{"run-history"},
		Args:    cobra.NoArgs,
	}
	command.AddCommand(
		newRunsListCommand(provider),
		newRunsShowCommand(provider),
		newRunsCancelCommand(provider),
	)
	return command
}

func newRunsListCommand(provider runtimeProvider) *cobra.Command {
	flags := new(runsListFlags)
	command := &cobra.Command{
		Use:          "ls",
		Short:        "List runs, newest first",
		Aliases:      []string{"list"},
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return flags.execute(cmd, provider)
		},
	}
	flags.register(command)
	completeFlag(command, sessionFlag, completeSessionIDs(provider))
	completeFlag(command, statusFlag, completeRunStatus)
	return command
}

type runsListFlags struct {
	sessionID          string
	statusNames        []string
	includeDescendants bool
	cursor             string
	limit              int
	asJSON             bool
}

func (r *runsListFlags) register(command *cobra.Command) {
	command.Flags().StringVarP(&r.sessionID, sessionFlag, "s", "", "Only runs from this session")
	command.Flags().StringSliceVar(&r.statusNames, statusFlag, nil, "Only these statuses: running, waiting, finished (repeatable)")
	command.Flags().BoolVar(&r.includeDescendants, "include-descendants", false, "Include subagent child runs")
	command.Flags().StringVar(&r.cursor, cursorFlag, "", "Opaque cursor returned by the previous page")
	addPageSizeFlag(command, &r.limit, "runs")
	command.Flags().BoolVar(&r.asJSON, jsonFlag, false, "Write the page as JSON")
}

func (r *runsListFlags) execute(cmd *cobra.Command, provider runtimeProvider) error {
	statuses, err := parseRunStatuses(r.statusNames)
	if err != nil {
		return err
	}
	pageSize, err := conversation.NewPageSize(r.limit)
	if err != nil {
		return err
	}
	query := conversation.RunQuery{
		SessionID: r.sessionID, Statuses: statuses, IncludeDescendants: r.includeDescendants,
		Cursor: r.cursor, PageSize: pageSize,
	}
	if err := query.Validate(); err != nil {
		return err
	}
	runtime, err := provider.Open(cmd)
	if err != nil {
		return err
	}
	if r.includeDescendants && !runtime.SupportsFeature(protocol.FeatureChildRuns) {
		return fmt.Errorf("runtime capability %q was not negotiated", protocol.FeatureChildRuns)
	}
	page, err := runtime.ListRuns(cmd.Context(), query)
	if err != nil {
		return err
	}
	if err := page.Validate(); err != nil {
		return fmt.Errorf("list runs: %w", err)
	}
	if r.asJSON {
		return writeRunPageJSON(cmd.OutOrStdout(), page)
	}
	if err := writeRunList(cmd, page); err != nil {
		return err
	}
	if page.NextCursor != "" {
		_, err = fmt.Fprintf(cmd.ErrOrStderr(), "more runs: --cursor %s\n", page.NextCursor)
	}
	return err
}

func writeRunList(cmd *cobra.Command, page conversation.RunPage) error {
	writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	for _, run := range page.Items {
		if _, err := fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\n",
			run.ID, runScope(run), run.Status, runModel(run), run.SessionID,
		); err != nil {
			return err
		}
	}
	return writer.Flush()
}

func newRunsShowCommand(provider runtimeProvider) *cobra.Command {
	var asJSON bool
	var target protocol.GetRunRequest
	command := &cobra.Command{
		Use:          "show <run-id>",
		Short:        "Show one authoritative run projection",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			target.RunID = args[0]
			run, err := runtime.GetRun(cmd.Context(), target)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSONLine(cmd.OutOrStdout(), run)
			}
			return writeRunDetails(cmd, *run)
		},
	}
	registerRunIdentity(command, &target.SessionKey)
	completeFlag(command, sessionFlag, completeSessionIDs(provider))
	command.Flags().BoolVar(&asJSON, jsonFlag, false, "Write the run as JSON")
	command.ValidArgsFunction = completeFirstRunArgument(provider)
	return command
}

func registerRunIdentity(command *cobra.Command, key *protocol.SessionKey) {
	command.Flags().StringVarP(&key.SessionID, sessionFlag, "s", "", "Session ID from runs ls")
	command.Flags().StringVar(&key.HistoryID, "history", "", "History ID from runs ls --json")

	for _, name := range []string{sessionFlag, "history"} {
		if err := command.MarkFlagRequired(name); err != nil {
			panic(err)
		}
	}
}

func writeRunDetails(cmd *cobra.Command, detail protocol.RunDetail) error {
	run := detail.Run
	writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	rows := [][2]string{
		{"id", run.ID}, {"session", run.SessionID}, {"history", run.HistoryID}, {"root", run.RootRunID},
		{"status", string(run.Status)}, {"model", run.Model.Provider + "/" + run.Model.Model},
		{"calls", fmt.Sprint(detail.CallsUsed)}, {"steps", fmt.Sprint(detail.Steps)}, {"active ms", detail.ActiveMS},
	}
	if run.ParentRunID != "" {
		rows = append(rows, [2]string{"parent", run.ParentRunID})
	}
	if run.Outcome != nil {
		outcome := string(run.Outcome.Kind)
		if run.Outcome.Detail != "" {
			outcome += format.Separator + run.Outcome.Detail
		}
		if problem := run.Outcome.Problem; problem != nil {
			outcome += format.Separator + problem.Message
		}
		if loss := run.Outcome.LossReason; loss != "" {
			outcome += format.Separator + string(loss)
		}
		rows = append(rows, [2]string{"outcome", outcome})
	}
	tokens := string(detail.Usage.Completeness)
	if detail.Usage.Completeness != protocol.UsageUnknown {
		tokens = fmt.Sprintf("%s in · %s out · %s cached (%s)", detail.Usage.Input, detail.Usage.Output, detail.Usage.CacheRead, tokens)
	}
	rows = append(rows, [2]string{"tokens", tokens})
	for _, row := range rows {
		if _, err := fmt.Fprintf(writer, "%s\t%s\n", row[0], row[1]); err != nil {
			return err
		}
	}
	return writer.Flush()
}

func newRunsCancelCommand(provider runtimeProvider) *cobra.Command {
	var key protocol.SessionKey
	var (
		reason string
		yes    bool
		asJSON bool
	)
	command := &cobra.Command{
		Use:          "cancel <run-id>",
		Short:        "Cancel a root run or one child subtree",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yes {
				return errors.New("refusing to cancel a run without --yes")
			}
			runtime, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			commandID := mutation.NewCommandID()
			request, err := runworkflow.PrepareCancellation(cmd.Context(), runtime, conversation.CancelRun{SessionKey: key, CommandID: commandID, RunID: args[0], Reason: reason})
			if err != nil {
				return err
			}
			replayPolicy, err := mutation.NewReplayPolicy(runtime.IdempotencyLimits(), time.Now)
			if err != nil {
				return fmt.Errorf("runtime command replay policy: %w", err)
			}
			replayGuard, err := replayPolicy.NewGuard()
			if err != nil {
				return fmt.Errorf("prepare run cancellation replay guard: %w", err)
			}
			result, err := mutation.Submit(cmd.Context(), replayPolicy, replayGuard, func(ctx context.Context) (protocol.Cancellation, error) {
				return runtime.CancelRun(ctx, request)
			})
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSONLine(cmd.OutOrStdout(), result)
			}
			outcome := ""
			if result.Outcome != nil {
				outcome = string(result.Outcome.Kind)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", result.RunID, result.State, outcome)
			return err
		},
	}
	registerRunIdentity(command, &key)
	completeFlag(command, sessionFlag, completeSessionIDs(provider))
	command.Flags().StringVar(&reason, "reason", "canceled from the CLI", "Record why the run was canceled")
	command.Flags().BoolVarP(&yes, yesFlag, "y", false, "Confirm cancellation")
	command.Flags().BoolVar(&asJSON, jsonFlag, false, "Write the cancellation result as JSON")
	command.ValidArgsFunction = completeFirstRunArgument(provider)
	return command
}

func parseRunStatuses(names []string) ([]protocol.RunStatus, error) {
	if len(names) == 0 {
		return nil, nil
	}
	statuses := make([]protocol.RunStatus, 0, len(names))
	for _, name := range names {
		status := protocol.RunStatus(strings.TrimSpace(name))
		if status == "" {
			return nil, errors.New("run status is empty")
		}
		statuses = append(statuses, status)
	}
	query := conversation.RunQuery{Statuses: statuses}
	if err := query.Validate(); err != nil {
		return nil, err
	}
	return statuses, nil
}

func completeRunStatus(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	items := []string{
		string(protocol.RunStatusRunning) + "\texecuting a segment",
		string(protocol.RunStatusWaiting) + "\twaiting for human input",
		string(protocol.RunStatusFinished) + "\tterminal run",
	}
	return filterCompletionPrefix(items, toComplete), cobra.ShellCompDirectiveNoFileComp
}

func completeFirstRunArgument(provider runtimeProvider) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		runtime, err := provider.Open(cmd)
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		page, err := runtime.ListRuns(cmd.Context(), conversation.RunQuery{
			IncludeDescendants: runtime.SupportsFeature(protocol.FeatureChildRuns), PageSize: conversation.MaximumPageSize(),
		})
		if err != nil || page.Validate() != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		items := make([]string, 0, len(page.Items))
		for _, run := range page.Items {
			items = append(items, fmt.Sprintf("%s\t%s · %s · %s", run.ID, runScope(run), run.Status, runModel(run)))
		}
		return filterCompletionPrefix(items, toComplete), cobra.ShellCompDirectiveNoFileComp
	}
}

func filterCompletionPrefix(items []string, prefix string) []string {
	filtered := items[:0]
	for _, item := range items {
		value, _, _ := strings.Cut(item, "\t")
		if strings.HasPrefix(value, prefix) {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func runScope(run conversation.Run) string {
	if run.Lineage.IsRoot() {
		return "root"
	}
	return "child of " + run.Lineage.ParentRunID()
}

func runModel(run conversation.Run) string {
	if run.Provider == "" {
		return "-"
	}
	return run.Provider + "/" + run.Model
}
