package cmd

import (
	"errors"
	"fmt"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/spf13/cobra"
)

func newSessionsCommand(provider runtimeProvider) *cobra.Command {
	sessions := &cobra.Command{
		Use:     "sessions",
		Short:   "Inspect and manage sessions",
		Aliases: []string{"session"},
		Args:    cobra.NoArgs,
	}
	sessions.AddCommand(
		newSessionsListCommand(provider),
		newSessionsShowCommand(provider),
		newSessionsUpdateCommand(provider),
		newSessionsRenameCommand(provider),
		newSessionsForkCommand(provider),
		newSessionsDeleteCommand(provider),
	)
	return sessions
}

func newSessionsUpdateCommand(provider runtimeProvider) *cobra.Command {
	var (
		title, workspace, model string
		favorite                bool
		revision                uint64
	)
	cmd := &cobra.Command{
		Use:          "update <session-id>",
		Short:        "Update session metadata, model, or workspace",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			update := conversation.UpdateSession{SessionID: args[0], ExpectedRevision: revision}
			if cmd.Flags().Changed(titleFlag) {
				update.Title = &title
			}
			if cmd.Flags().Changed(workspaceFlag) {
				resolved, err := provider.workspacePath(workspace)
				if err != nil {
					return err
				}
				update.Workspace = &resolved
			}
			if cmd.Flags().Changed(modelFlag) {
				ref, err := conversation.ParseModelRef(model)
				if err != nil {
					return err
				}
				update.Model = &ref
			}
			if cmd.Flags().Changed(favoriteFlag) {
				update.Favorite = &favorite
			}
			if err := update.Validate(); err != nil {
				return err
			}
			runtime, profile, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			if update.Workspace != nil && !profile.Supports(protocol.FeatureRelocate) {
				return fmt.Errorf("runtime capability %q was not negotiated", protocol.FeatureRelocate)
			}
			updated, err := runtime.UpdateSession(cmd.Context(), update)
			if err != nil {
				return err
			}
			return writeSessionJSON(cmd.OutOrStdout(), updated)
		},
	}
	cmd.Flags().StringVar(&title, titleFlag, "", "Replace the session title")
	cmd.Flags().StringVar(&workspace, workspaceFlag, "", "Relocate the session to this workspace")
	cmd.Flags().StringVar(&model, modelFlag, "", "Set the session model in provider/model form")
	cmd.Flags().BoolVar(&favorite, favoriteFlag, false, "Set whether the session is a favorite")
	addRevisionFlag(cmd, &revision)
	cmd.ValidArgsFunction = completeFirstSessionArgument(provider)
	return cmd
}

func newSessionsListCommand(provider runtimeProvider) *cobra.Command {
	var (
		query     conversation.SessionQuery
		limitRows = conversation.DefaultPageRows
		asJSON    bool
	)
	cmd := &cobra.Command{
		Use:          "ls",
		Short:        "List sessions, most recently touched first",
		Aliases:      []string{"list"},
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			pageSize, err := pageSizeFromFlag(cmd, limitRows)
			if err != nil {
				return err
			}
			query.PageSize = pageSize
			if query.Workspace != "" {
				resolved, err := provider.workspacePath(query.Workspace)
				if err != nil {
					return err
				}
				query.Workspace = resolved
			}
			runtime, err := provider.Runtime(cmd)
			if err != nil {
				return err
			}
			page, err := runtime.ListSessions(cmd.Context(), query)
			if err != nil {
				return err
			}
			if asJSON {
				return writeSessionPageJSON(cmd.OutOrStdout(), page)
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			for _, session := range page.Items {
				title := session.Title
				if title == "" {
					title = "(untitled)"
				}
				if _, fprintfErr := fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", session.ID, relativeAge(session.UpdatedAt), title, sessionWorkspaceLabel(session)); fprintfErr != nil {
					return fprintfErr
				}
			}
			if flushErr := w.Flush(); flushErr != nil {
				return flushErr
			}
			if page.NextCursor != "" {
				_, err = fmt.Fprintf(cmd.ErrOrStderr(), "more sessions: --cursor %s\n", page.NextCursor)
			}
			return err
		},
	}
	addPageSizeFlag(cmd, &limitRows, "sessions")
	cmd.Flags().StringVar(&query.Cursor, cursorFlag, "", "Opaque cursor returned by the previous page")
	cmd.Flags().StringVarP(&query.Search, "search", "q", "", "Search session titles and workspaces")
	cmd.Flags().StringVar(&query.Workspace, workspaceFlag, "", "Only sessions in this exact workspace")
	cmd.Flags().BoolVar(&asJSON, jsonFlag, false, "Write the page as JSON")
	return cmd
}

func sessionWorkspaceLabel(session conversation.Session) string {
	if session.Workspace.IsAvailable() {
		return session.Workspace.Path
	}
	return session.Workspace.Path + " (missing)"
}

func newSessionsShowCommand(provider runtimeProvider) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:          "show <session-id>",
		Short:        "Print a saved session transcript",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := provider.Runtime(cmd)
			if err != nil {
				return err
			}
			snapshot, err := runtime.GetSession(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if err := snapshot.Validate(); err != nil {
				return fmt.Errorf("show session: %w", err)
			}
			return writeSessionSnapshot(cmd, snapshot, asJSON)
		},
	}
	cmd.Flags().BoolVar(&asJSON, jsonFlag, false, "Write the authoritative cold snapshot as JSON")
	cmd.ValidArgsFunction = completeSessionIDs(provider)
	return cmd
}

func writeSessionSnapshot(cmd *cobra.Command, snapshot conversation.SessionSnapshot, asJSON bool) error {
	if asJSON {
		return writeSessionSnapshotJSON(cmd.OutOrStdout(), snapshot)
	}
	if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s · %s\n", snapshot.Session.Title, sessionWorkspaceLabel(snapshot.Session)); err != nil {
		return err
	}
	return writeSessionTranscript(cmd.OutOrStdout(), snapshot)
}

func newSessionsRenameCommand(provider runtimeProvider) *cobra.Command {
	var revision uint64
	cmd := &cobra.Command{
		Use:          "rename <session-id> <title>",
		Short:        "Rename a session",
		Args:         cobra.ExactArgs(2),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := provider.Runtime(cmd)
			if err != nil {
				return err
			}
			title := args[1]
			updated, err := runtime.UpdateSession(cmd.Context(), conversation.UpdateSession{
				SessionID: args[0], Title: &title, ExpectedRevision: revision,
			})
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s\t%d\t%s\n", updated.ID, updated.Revision, updated.Title)
			return err
		},
	}
	addRevisionFlag(cmd, &revision)
	cmd.ValidArgsFunction = completeFirstSessionArgument(provider)
	return cmd
}

func newSessionsForkCommand(provider runtimeProvider) *cobra.Command {
	var (
		fromRun string
		title   string
	)
	cmd := &cobra.Command{
		Use:          "fork <session-id>",
		Short:        "Fork a session at a run boundary",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, profile, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			idempotency := profile.IdempotencyLimits()
			policy, err := mutation.NewReplayPolicy(idempotency, time.Now)
			if err != nil {
				return err
			}
			journal, err := provider.workbench(idempotency.Namespace)
			if err != nil {
				return err
			}
			forked, err := session.Fork(cmd.Context(), runtime, journal, conversation.ForkSession{
				SessionID: args[0], FromRunID: fromRun, Title: title,
			}, policy)
			closeErr := journal.Close()
			if err != nil {
				return errors.Join(err, closeErr)
			}
			if cleanupErr := errors.Join(forked.LocalCleanupError, closeErr); cleanupErr != nil {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "session forked. Local state cleanup is pending (%v)\n", cleanupErr)
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), forked.Session.ID)
			return err
		},
	}
	cmd.Flags().StringVar(&fromRun, "from-run", "", "Fork through this root run (default: complete session)")
	cmd.Flags().StringVar(&title, titleFlag, "", "Title for the fork")
	cmd.ValidArgsFunction = completeSessionIDs(provider)
	return cmd
}

func newSessionsDeleteCommand(provider runtimeProvider) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:          "delete <session-id>",
		Short:        "Delete a session",
		Aliases:      []string{"rm"},
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yes {
				return errors.New("refusing to delete without --yes")
			}
			runtime, profile, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			idempotency := profile.IdempotencyLimits()
			replayPolicy, err := mutation.NewReplayPolicy(idempotency, time.Now)
			if err != nil {
				return fmt.Errorf("runtime command replay policy: %w", err)
			}
			authoring, err := provider.workbench(idempotency.Namespace)
			if err != nil {
				return err
			}
			result, err := session.Delete(
				cmd.Context(), runtime, authoring, args[0],
				replayPolicy,
				mutation.AcknowledgementBackoff(),
			)
			closeErr := authoring.Close()
			if err != nil {
				return errors.Join(err, closeErr)
			}
			if cleanupErr := errors.Join(result.LocalCleanupError, closeErr); cleanupErr != nil {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "session deleted. Local state cleanup is pending (%v)\n", cleanupErr)
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), args[0])
			return err
		},
	}
	cmd.Flags().BoolVarP(&yes, yesFlag, "y", false, "Confirm deletion")
	cmd.ValidArgsFunction = completeSessionIDs(provider)
	return cmd
}

func completeFirstSessionArgument(provider runtimeProvider) cobra.CompletionFunc {
	complete := completeSessionIDs(provider)
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return complete(cmd, args, toComplete)
	}
}

func completeSessionIDs(provider runtimeProvider) cobra.CompletionFunc {
	return func(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		runtime, err := provider.Runtime(cmd)
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		page, err := runtime.ListSessions(cmd.Context(), conversation.SessionQuery{
			PageSize: conversation.MaximumPageSize(),
			IDPrefix: toComplete,
		})
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		items := make([]string, 0, len(page.Items))
		for _, session := range page.Items {
			items = append(items, session.ID+"\t"+session.Title)
		}
		return items, cobra.ShellCompDirectiveNoFileComp
	}
}

func relativeAge(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	amount, unit, recent := format.Elapsed(time.Since(t))
	if recent {
		return "just now"
	}
	return strconv.Itoa(amount) + unit + " ago"
}
