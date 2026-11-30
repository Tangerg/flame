package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/delivery"
)

func run(args []string, output io.Writer) (err error) {
	flags := flag.NewFlagSet("pluginpack", flag.ContinueOnError)
	source := flags.String("source", "", "absolute completed plugin build directory")
	archive := flags.String("archive", "", "optional new ZIP output outside the source")
	osName := flags.String("os", "", "native target operating system")
	arch := flags.String("arch", "", "native target architecture")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || !filepath.IsAbs(*source) {
		return errors.New("pluginpack: an absolute source directory is required")
	}
	physicalSource, err := filepath.EvalSymlinks(*source)
	if err != nil {
		return err
	}
	writer := io.Discard
	var out *stagedArchive
	if *archive != "" {
		out, err = stageArchive(physicalSource, *archive)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, out.discard()) }()
		writer = out.file
	}
	release, err := pluginpackage.BuildRelease(context.Background(), *source, pluginpackage.BuildTarget{OS: *osName, Arch: *arch}, writer, delivery.Contract().HasUnaryQuery)
	if err != nil {
		return err
	}
	if out != nil {
		if err := out.publish(); err != nil {
			return err
		}
	}
	encoded, err := json.Marshal(struct {
		Package string `json:"package"`
		Version string `json:"version"`
		Release string `json:"release"`
	}{release.Manifest.Package, release.Manifest.Version, release.Digest.String()})
	if err != nil {
		return err
	}
	_, err = output.Write(append(encoded, '\n'))
	return err
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type stagedArchive struct {
	file        *os.File
	destination string
}

func stageArchive(physicalSource, path string) (*stagedArchive, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("pluginpack: archive must be absolute")
	}
	physicalParent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	destination := filepath.Join(physicalParent, filepath.Base(path))
	relative, err := filepath.Rel(physicalSource, destination)
	if err != nil || filepath.IsLocal(relative) {
		return nil, errors.New("pluginpack: archive must be outside source")
	}
	if _, err := os.Lstat(destination); err == nil {
		return nil, &os.PathError{Op: "create archive", Path: destination, Err: os.ErrExist}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	file, err := os.CreateTemp(physicalParent, ".flame-pluginpack-*.tmp")
	if err != nil {
		return nil, err
	}
	return &stagedArchive{file: file, destination: destination}, nil
}

func (a *stagedArchive) publish() error {
	if err := a.file.Sync(); err != nil {
		return err
	}
	if err := a.file.Close(); err != nil {
		return err
	}
	// The exact name becomes visible only after the bytes are complete, and a
	// racing publication must retain its original file.
	return os.Link(a.file.Name(), a.destination)
}

func (a *stagedArchive) discard() error {
	err := a.file.Close()
	if errors.Is(err, os.ErrClosed) {
		err = nil
	}
	return errors.Join(err, os.Remove(a.file.Name()))
}
