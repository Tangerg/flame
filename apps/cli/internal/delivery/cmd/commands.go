package cmd

import (
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/spf13/cobra"
)

func newCommandsCommand(provider runtimeProvider) *cobra.Command {
	root := &cobra.Command{Use: "commands", Short: "Check original Runtime command identities"}
	pending := &cobra.Command{Use: "pending", Short: "List unconfirmed workbench writes for this Runtime store", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		connection, err := provider.Open(cmd)
		if err != nil {
			return err
		}
		store, err := connection.CommandStore()
		if err != nil {
			return err
		}
		writes, err := store.PendingWrites()
		if err != nil {
			return err
		}
		type identity struct {
			Method      string              `json:"method"`
			Key         authoring.CommandID `json:"key"`
			Scope       string              `json:"scope"`
			ReplayUntil time.Time           `json:"replayUntil"`
		}
		list := make([]identity, 0, len(writes))
		for _, entry := range writes {
			list = append(list, identity{entry.Method, entry.CommandID, entry.Replay.Namespace(), entry.Replay.Until()})
		}
		return writeList(cmd, list)
	}}
	var acknowledge bool
	var query, retire, key string
	get := &cobra.Command{Use: "get", Short: "Read the receipt and available result without executing a command", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		request, err := decodeRequest[protocol.GetCommandRequest](query)
		if err != nil {
			return err
		}
		connection, err := provider.Open(cmd)
		if err != nil {
			return err
		}
		value, err := connection.GetCommand(cmd.Context(), request)
		if err != nil {
			return err
		}
		if err := writeJSONLine(cmd.OutOrStdout(), value); err != nil || !acknowledge {
			return err
		}
		if request.Component != nil {
			return fmt.Errorf("a component command does not belong to this workbench")
		}
		store, err := connection.CommandStore()
		if err != nil {
			return err
		}
		return store.AcknowledgeWrite(value)
	}}
	get.Flags().BoolVar(&acknowledge, "acknowledge", false, "Remove a pending local write after reading its matching final outcome")
	get.Flags().StringVar(&query, requestFlag, "{}", "Original key, optional includeResult and waitMs as JSON")
	seal := &cobra.Command{Use: "retire", Short: "Fence a command only when it has never been dispatched", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		request, err := decodeRequest[protocol.RetireCommandRequest](retire)
		if err != nil {
			return err
		}
		commandID := authoring.CommandID(key)
		if commandID == "" {
			commandID = mutation.NewCommandID()
		}
		if err := commandID.Validate(); err != nil {
			return err
		}
		connection, err := provider.Open(cmd)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(cmd.ErrOrStderr(), "command-id:", commandID); err != nil {
			return err
		}
		value, err := connection.RetireCommand(cmd.Context(), request, commandID)
		if err != nil {
			return err
		}
		return writeJSONLine(cmd.OutOrStdout(), value)
	}}
	seal.Flags().StringVar(&retire, requestFlag, "{}", "Original key as JSON")
	seal.Flags().StringVar(&key, commandIDFlag, "", "Separate command identity for this retirement")
	root.AddCommand(get, seal, pending)
	return root
}
