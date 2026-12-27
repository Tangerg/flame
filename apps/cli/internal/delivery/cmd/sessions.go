package cmd

import (
	"context"
	"errors"
	"fmt"
	"text/tabwriter"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/spf13/cobra"
)

func newSessionsCommand(provider runtimeProvider) *cobra.Command {
	sessions := &cobra.Command{
		Use:     "sessions",
		Short:   "Inspect and manage sessions",
		Aliases: []string{"session"},
	}
	sessions.AddCommand(
		newSessionsListCommand(provider),
		newSessionsShowCommand(provider),
		newSessionsUpdateCommand(provider),
		newSessionsFavoriteCommand(provider),
		newSessionsDefaultsCommand(provider),
		newSessionsRenameCommand(provider),
		newSessionsForkCommand(provider),
		newSessionsAcknowledgeCommand(provider),
		newSessionsDeleteCommand(provider),
	)
	return sessions
}

func newSessionsFavoriteCommand(provider runtimeProvider) *cobra.Command {
	var version string
	cmd := &cobra.Command{
		Use:          "favorite <session-id> <on|off>",
		Short:        "Set a session favorite using its preferences version",
		Args:         cobra.ExactArgs(2),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if args[1] != "on" && args[1] != "off" {
				return errors.New("favorite expects on or off")
			}
			if version == "" {
				return errors.New("--preferences-version is required")
			}
			runtime, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			request := protocol.SetFavoriteRequest{
				SessionID: args[0], Preferences: protocol.Preferences{Version: version, Favorite: args[1] == "on"},
			}
			if _, err := runtime.SetFavorite(cmd.Context(), request); err != nil {
				return about("session", args[0], err)
			}
			return writeSavedSession(cmd, runtime, request.SessionID)
		},
	}
	cmd.Flags().StringVar(&version, "preferences-version", "", "Use preferencesVersion from sessions ls --json")
	cmd.ValidArgsFunction = completeFirstSessionArgument(provider)
	return cmd
}

func writeSavedSession(cmd *cobra.Command, runtime Runtime, id string) error {
	current, err := runtime.ReadSessionInfo(cmd.Context(), id)
	if err != nil {
		return fmt.Errorf("change saved, read session %s: %w", id, err)
	}
	return writeSessionJSON(cmd.OutOrStdout(), current)
}

func newSessionsDefaultsCommand(provider runtimeProvider) *cobra.Command {
	var version, model string
	var calls int64
	var clearModel, clearCalls bool
	cmd := &cobra.Command{
		Use:   "defaults <session-id>",
		Short: "Choose defaults for future runs in a session",
		Args:  cobra.ExactArgs(1), SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			request := protocol.SetSessionDefaultsRequest{SessionID: args[0], Version: version}
			if clearModel {
				request.Model = protocol.Clear[protocol.SessionModel]()
			} else if cmd.Flags().Changed(modelFlag) {
				ref, err := conversation.ParseModelRef(model)
				if err != nil {
					return err
				}
				request.Model = protocol.Set(protocol.SessionModel{Provider: ref.Provider, Model: ref.Model})
			}
			if clearCalls {
				request.MaxModelCalls = protocol.Clear[int64]()
			} else if cmd.Flags().Changed("max-model-calls") {
				if calls <= 0 {
					return errors.New("--max-model-calls must be positive")
				}
				request.MaxModelCalls = protocol.Set(calls)
			}
			if request.Model.IsZero() && request.MaxModelCalls.IsZero() {
				return errors.New("select a default to set or clear")
			}
			if version == "" {
				return errors.New("--defaults-version is required")
			}
			runtime, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			if _, err := runtime.SetSessionDefaults(cmd.Context(), request); err != nil {
				return about("session", args[0], err)
			}
			return writeSavedSession(cmd, runtime, request.SessionID)
		},
	}
	cmd.Flags().StringVar(&version, "defaults-version", "", "Use session.defaultsVersion from sessions show --json")
	cmd.Flags().StringVar(&model, modelFlag, "", "Set the session model in provider/model form")
	cmd.Flags().Int64Var(&calls, "max-model-calls", 0, "Limit model calls in a new run tree")
	cmd.Flags().BoolVar(&clearModel, "clear-model", false, "Use the runtime model")
	cmd.Flags().BoolVar(&clearCalls, "clear-max-model-calls", false, "Remove the session model call limit")
	cmd.MarkFlagsMutuallyExclusive(modelFlag, "clear-model")
	cmd.MarkFlagsMutuallyExclusive("max-model-calls", "clear-max-model-calls")
	cmd.ValidArgsFunction = completeFirstSessionArgument(provider)
	return cmd
}

func newSessionsUpdateCommand(provider runtimeProvider) *cobra.Command {
	var title, version string
	cmd := &cobra.Command{
		Use:          "update <session-id>",
		Short:        "Update session metadata or workspace",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			update := conversation.UpdateSession{SessionID: args[0], Version: version}
			if cmd.Flags().Changed(titleFlag) {
				update.Title = &title
			}
			if cmd.Flags().Changed(workspaceFlag) {
				workspace, err := provider.workspace(cmd)
				if err != nil {
					return err
				}
				update.Workspace = &workspace
			}
			if err := update.Validate(); err != nil {
				return err
			}
			runtime, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			if update.Workspace != nil && !runtime.SupportsFeature(protocol.FeatureRelocate) {
				return fmt.Errorf("runtime capability %q was not negotiated", protocol.FeatureRelocate)
			}
			updated, err := runtime.UpdateSession(cmd.Context(), update)
			if err != nil {
				return about("session", args[0], err)
			}
			return writeSessionJSON(cmd.OutOrStdout(), updated)
		},
	}
	cmd.Flags().StringVar(&title, titleFlag, "", "Replace the session title")
	cmd.Flags().String(workspaceFlag, "", "Relocate the session to this workspace")
	addSessionVersionFlag(cmd, &version)
	cmd.ValidArgsFunction = completeFirstSessionArgument(provider)
	return cmd
}

func newSessionsListCommand(provider runtimeProvider) *cobra.Command {
	var (
		query     conversation.SessionQuery
		limitRows int
		asJSON    bool
	)
	cmd := &cobra.Command{
		Use:          "ls",
		Short:        "List sessions, most recently touched first",
		Aliases:      []string{"list"},
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var err error
			query.PageSize, err = pageSize(limitRows)
			if err != nil {
				return err
			}
			query.Workspace, err = provider.workspace(cmd)
			if err != nil {
				return err
			}
			runtime, err := provider.Open(cmd)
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
				if _, fprintfErr := fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", session.ID, format.Ago(session.LastActivityAt), title, sessionWorkspaceLabel(session)); fprintfErr != nil {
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
	cmd.Flags().String(workspaceFlag, "", "Only sessions in this exact workspace")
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
			runtime, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			snapshot, err := runtime.ReadSessionTranscript(cmd.Context(), args[0])
			if err != nil {
				return about("session", args[0], err)
			}
			return writeSessionSnapshot(cmd, snapshot, asJSON)
		},
	}
	cmd.Flags().BoolVar(&asJSON, jsonFlag, false, "Write the complete saved transcript as JSON")
	cmd.ValidArgsFunction = completeSessionIDs(provider)
	return cmd
}

func writeSessionSnapshot(cmd *cobra.Command, snapshot conversation.View, asJSON bool) error {
	if asJSON {
		return writeSessionSnapshotJSON(cmd.OutOrStdout(), snapshot)
	}
	if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s · %s\n", snapshot.Info.Title, sessionWorkspaceLabel(snapshot.Session())); err != nil {
		return err
	}
	return writeSessionTranscript(cmd.OutOrStdout(), snapshot)
}

func newSessionsRenameCommand(provider runtimeProvider) *cobra.Command {
	var version string
	cmd := &cobra.Command{
		Use:          "rename <session-id> <title>",
		Short:        "Rename a session",
		Args:         cobra.ExactArgs(2),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			title := args[1]
			updated, err := runtime.UpdateSession(cmd.Context(), conversation.UpdateSession{
				SessionID: args[0], Title: &title, Version: version,
			})
			if err != nil {
				return about("session", args[0], err)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", updated.ID, updated.Version, updated.Title)
			return err
		},
	}
	addSessionVersionFlag(cmd, &version)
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
			runtime, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			forked, err := runtime.ForkSession(cmd.Context(), conversation.ForkSession{
				SessionID: args[0], FromRunID: fromRun, Title: title,
			})
			if err != nil {
				return about("session", args[0], err)
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), forked.ID)
			return err
		},
	}
	cmd.Flags().StringVar(&fromRun, "from-run", "", "Fork through this root run (default: complete session)")
	cmd.Flags().StringVar(&title, titleFlag, "", "Title for the fork")
	cmd.ValidArgsFunction = completeSessionIDs(provider)
	return cmd
}

func newSessionsAcknowledgeCommand(provider runtimeProvider) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:          "acknowledge <session-id>",
		Short:        "Name the actions that hold a session and continue it once they are checked",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			snapshot, err := runtime.GetSession(cmd.Context(), args[0])
			if err != nil {
				return about("session", args[0], err)
			}
			held := snapshot.Session()
			if len(held.Current.Unresolved) == 0 {
				return nil
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), format.Unresolved(held.Current.Unresolved)); err != nil {
				return err
			}
			if !yes {
				return errors.New("refusing to continue without --yes")
			}
			err = runtime.AcknowledgeEffects(cmd.Context(), held)
			return about("session", args[0], err)
		},
	}
	cmd.Flags().BoolVarP(&yes, yesFlag, "y", false, "Confirm that the actions are checked")
	cmd.ValidArgsFunction = completeFirstSessionArgument(provider)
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
			runtime, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			if err := deleteSession(cmd.Context(), runtime, args[0]); err != nil {
				return about("session", args[0], err)
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), args[0])
			return err
		},
	}
	cmd.Flags().BoolVarP(&yes, yesFlag, "y", false, "Confirm deletion")
	cmd.ValidArgsFunction = completeSessionIDs(provider)
	return cmd
}

// deleteSession first settles an earlier deletion without an answer, because
// the session cannot be read any more if that took effect.
func deleteSession(ctx context.Context, runtime Runtime, id string) error {
	deleted, err := runtime.SettleDeletion(ctx, id)
	if err != nil || deleted {
		return err
	}
	snapshot, err := runtime.GetSession(ctx, id)
	if err != nil {
		return err
	}
	return runtime.DeleteSession(ctx, snapshot.Session().Deletion())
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
		runtime, err := provider.Open(cmd)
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
