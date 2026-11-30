package cmd

import (
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/pluginarchive"
	"github.com/Tangerg/frame/value"
	"github.com/spf13/cobra"
)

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
