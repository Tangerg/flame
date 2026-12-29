package cmd

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
)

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
