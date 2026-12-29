package main

import (
	"context"
	"fmt"
	"os"

	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/delivery"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "worktree writer: the original receipt directory and Git executable are required")
		os.Exit(2)
	}
	if err := workspaceadapter.RunTaskWriter(context.Background(), os.Args[1], os.Args[2], os.Stdin, delivery.EncodeTaskReceipt, delivery.EncodeTaskRefusal); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
