package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"golang.org/x/tools/go/packages"
)

func main() {
	source := flag.String("source", "", "Desktop package source directory")
	receiver := flag.String("receiver", "", "actual exported service receiver")
	output := flag.String("out", "", "generated Desktop TypeScript path")
	flag.Parse()
	if *source == "" || *receiver == "" || *output == "" || flag.NArg() != 0 {
		fail(errors.New("source, receiver and out are required"))
	}
	contract, err := loadContract(*source, *receiver)
	if err != nil {
		fail(err)
	}
	desktop, err := render(contract)
	if err != nil {
		fail(err)
	}
	if err := os.MkdirAll(filepath.Dir(*output), filesystem.SharedDirectoryMode); err != nil {
		fail(err)
	}
	if err := os.WriteFile(*output, desktop, filesystem.SharedFileMode); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "bridgegen:", err)
	os.Exit(1)
}

func loadContract(source, receiver string) (*contract, error) {
	loaded, err := packages.Load(&packages.Config{
		Dir: source,
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedSyntax |
			packages.NeedTypesInfo | packages.NeedImports | packages.NeedFiles,
	}, "./internal/bridge")
	if err != nil {
		return nil, err
	}
	if len(loaded) != 1 {
		return nil, fmt.Errorf("expected one pure bridge package, got %d", len(loaded))
	}
	pkg := loaded[0]
	if len(pkg.Errors) != 0 {
		return nil, fmt.Errorf("load bridge types: %v", pkg.Errors)
	}
	graph, events, err := newGraph(pkg.Types, pkg.Syntax)
	if err != nil {
		return nil, err
	}
	methods, err := readMethods(source, receiver, graph)
	if err != nil {
		return nil, err
	}
	for _, event := range events {
		if _, err := graph.named(event.payload); err != nil {
			return nil, err
		}
	}
	if _, err := graph.named("DesktopFailure"); err != nil {
		return nil, err
	}
	if err := graph.refine(bridge.Rules()); err != nil {
		return nil, err
	}
	return &contract{definitions: graph.definitions, methods: methods, events: events}, nil
}
