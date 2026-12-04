package cmd

import (
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/pluginarchive"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/releasecatalog"
	"github.com/Tangerg/frame/sdk/go/value"
	"github.com/spf13/cobra"
)

func newPluginSearchCommand() *cobra.Command {
	var source string
	command := &cobra.Command{
		Use:         "search [query]",
		Short:       "Find releases in an HTTPS plugin catalog",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{configIndependentAnnotation: annotationSet},
		RunE: func(cmd *cobra.Command, args []string) error {
			index, err := (releasecatalog.Client{}).Read(cmd.Context(), source)
			if err != nil {
				return err
			}
			query := ""
			if len(args) != 0 {
				query = args[0]
			}
			return writePage(cmd, index.Search(query))
		},
	}
	command.Flags().StringVar(&source, "catalog", "", "HTTPS release catalog URL")
	_ = command.MarkFlagRequired("catalog")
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
