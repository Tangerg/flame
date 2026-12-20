package cmd

import (
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/spf13/cobra"
)

func newCommandsCommand(provider runtimeProvider) *cobra.Command {
	root := &cobra.Command{Use: "commands", Short: "Check original Runtime command identities"}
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
		return writeJSONLine(cmd.OutOrStdout(), value)
	}}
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
	root.AddCommand(get, seal)
	return root
}
