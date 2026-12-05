package main

import (
	"fmt"
	"os"

	"github.com/Tangerg/flame/sdk/go/sandbox"
)

func main() {
	if err := sandbox.EnterPluginIsolation(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
