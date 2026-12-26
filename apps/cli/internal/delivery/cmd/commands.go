package cmd

import (
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/spf13/cobra"
)

func newCommandsCommand(provider runtimeProvider) *cobra.Command {
	root := &cobra.Command{Use: "commands", Short: "Check original Runtime command identities"}
	pending := &cobra.Command{Use: "pending", Short: "List the commands to this Runtime store whose end nobody has seen", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		connection, err := provider.Open(cmd)
		if err != nil {
			return err
		}
		commands, err := connection.Journal()
		if err != nil {
			return err
		}
		entries, err := commands.Pending()
		if err != nil {
			return err
		}
		type identity struct {
			Method      string             `json:"method"`
			Key         mutation.CommandID `json:"key"`
			Scope       string             `json:"scope"`
			ReplayUntil time.Time          `json:"replayUntil"`
		}
		list := make([]identity, 0, len(entries))
		for _, entry := range entries {
			list = append(list, identity{entry.Method, entry.ID, connection.Discovery().Scope, entry.Until})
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
			return errors.New("the command of a component is not recorded here")
		}
		commands, err := connection.Journal()
		if err != nil {
			return err
		}
		return commands.Acknowledge(value)
	}}
	get.Flags().BoolVar(&acknowledge, "acknowledge", false, "Forget the pending command once its final outcome has been read")
	get.Flags().StringVar(&query, requestFlag, "{}", "Original key, optional includeResult and waitMs as JSON")
	seal := &cobra.Command{Use: "retire", Short: "Fence a command only when it has never been dispatched", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		request, err := decodeRequest[protocol.RetireCommandRequest](retire)
		if err != nil {
			return err
		}
		commandID := mutation.CommandID(key)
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
		commands, err := connection.Journal()
		if err != nil {
			return err
		}
		value, err := connection.RetireCommand(cmd.Context(), request, commandID)
		if err != nil {
			return err
		}
		return errors.Join(writeJSONLine(cmd.OutOrStdout(), value), commands.Forget(mutation.CommandID(request.Key)))
	}}
	seal.Flags().StringVar(&retire, requestFlag, "{}", "Original key as JSON")
	seal.Flags().StringVar(&key, commandIDFlag, "", "Separate command identity for this retirement")
	root.AddCommand(get, seal, pending)
	return root
}
