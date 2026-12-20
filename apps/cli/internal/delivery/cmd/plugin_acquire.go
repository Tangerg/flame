package cmd

import (
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/pluginarchive"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"

	"github.com/Tangerg/frame/sdk/go/value"
	"github.com/spf13/cobra"
)

func newPluginSearchCommand(provider runtimeProvider) *cobra.Command {
	var catalog string
	command := &cobra.Command{Use: "search [query]", Short: "Search trusted Runtime plugin catalogs", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		runtime, err := requirePluginRuntime(cmd, provider)
		if err != nil {
			return err
		}
		query := ""
		if len(args) > 0 {
			query = args[0]
		}
		entries, err := runtime.ListPluginCatalog(cmd.Context(), catalog, query)
		if err != nil {
			return err
		}
		return writeList(cmd, entries)
	}}
	command.Flags().StringVar(&catalog, "catalog", "", "Trusted catalog ID")
	return command
}

func newPluginUploadCommand(provider runtimeProvider) *cobra.Command {
	var key string
	command := &cobra.Command{Use: "upload <local-directory-or-zip>", Short: "Upload a built package and return its installation source", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		runtime, err := requirePluginRuntime(cmd, provider)
		if err != nil {
			return err
		}
		id := authoring.CommandID(key)
		if id == "" {
			id = mutation.NewCommandID()
		}
		if err := id.Validate(); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(cmd.ErrOrStderr(), "command-id:", id); err != nil {
			return err
		}
		source, err := runtime.UploadPackage(cmd.Context(), args[0], id)
		if err != nil {
			return err
		}
		return writeJSONLine(cmd.OutOrStdout(), source)
	}}
	command.Flags().StringVar(&key, commandIDFlag, "", "Command identity for this exact package upload")
	return command
}

func newPluginAcquireCommand() *cobra.Command {
	var checksum, output string
	command := &cobra.Command{
		Use:         "acquire <https-url>",
		Short:       "Download one pinned plugin archive to the CLI machine",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{configIndependentAnnotation: annotationSet},
		RunE: func(cmd *cobra.Command, args []string) error {
			expected, err := value.ParseDigest(checksum)
			if err != nil {
				return fmt.Errorf("plugin archive sha256: %w", err)
			}
			path, err := pluginarchive.Acquire(cmd.Context(), args[0], output, expected)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), path)
			return err
		},
	}
	command.Flags().StringVar(&checksum, "sha256", "", "Expected SHA-256 of the archive bytes")
	command.Flags().StringVar(&output, "output", "", "Absolute local archive path in an existing directory")
	_ = command.MarkFlagRequired("sha256")
	_ = command.MarkFlagRequired("output")
	return command
}
