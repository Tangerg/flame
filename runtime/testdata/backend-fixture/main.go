package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/testsupport/backendfixture"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 3 {
		return errors.New("fixture: expected proxy endpoint or blocked marker")
	}
	switch os.Args[1] {
	case "proxy":
		return backendfixture.Forward(context.Background(), os.Args[2])
	case "isolation":
		return backendfixture.ServeIsolation(context.Background())
	case "blocked":
		if err := os.WriteFile(os.Args[2], []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
			return err
		}
		_, err := io.Copy(io.Discard, os.Stdin)
		return err
	default:
		return errors.New("fixture: unknown mode")
	}
}
