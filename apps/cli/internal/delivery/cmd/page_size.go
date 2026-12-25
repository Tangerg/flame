package cmd

import (
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/spf13/cobra"
)

const pageSizeFlag = "limit"

func addPageSizeFlag(command *cobra.Command, rows *int, noun string) {
	command.Flags().IntVarP(rows, pageSizeFlag, "n", conversation.DefaultPageRows, fmt.Sprintf("Maximum %s to return (up to %d)", noun, conversation.MaximumPageRows))
}

func pageSize(rows int) (conversation.PageSize, error) {
	size, err := conversation.NewPageSize(rows)
	if err != nil {
		return size, fmt.Errorf("--%s %w", pageSizeFlag, err)
	}
	return size, nil
}
