package main

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"os"

	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: goapi output.json")
	}
	api, err := loadPublicGoAPI()
	if err != nil {
		return err
	}
	data, err := json.Marshal(api, jsontext.WithIndent("  "), json.Deterministic(true))
	if err != nil {
		return err
	}
	return os.WriteFile(args[0], append(data, '\n'), filesystem.SharedFileMode)
}
