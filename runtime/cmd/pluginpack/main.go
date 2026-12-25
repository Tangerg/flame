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
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/releasecatalog"
	"github.com/Tangerg/frame/runtime/distribution"
	"github.com/Tangerg/frame/sdk/go/value"
)

func run(args []string, output io.Writer) (err error) {
	flags := flag.NewFlagSet("pluginpack", flag.ContinueOnError)
	source := flags.String("source", "", "absolute completed plugin build directory")
	archive := flags.String("archive", "", "optional new ZIP output outside the source")
	archiveURL := flags.String("archive-url", "", "HTTPS archive URL for a release catalog entry")
	osName := flags.String("os", "", "native target operating system")
	arch := flags.String("arch", "", "native target architecture")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || !filepath.IsAbs(*source) {
		return errors.New("pluginpack: an absolute source directory is required")
	}
	if *archiveURL != "" && *archive == "" {
		return errors.New("pluginpack: publishing a catalog entry requires an archive")
	}
	physicalSource, err := filepath.EvalSymlinks(*source)
	if err != nil {
		return err
	}
	writer := io.Discard
	hash := value.NewDigester()
	var out *stagedArchive
	if *archive != "" {
		out, err = stageArchive(physicalSource, *archive)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, out.discard()) }()
		writer = io.MultiWriter(out.file, hash)
	}
	release, err := pluginpackage.BuildRelease(context.Background(), *source, plugin.Target{OS: *osName, Arch: *arch}, writer, delivery.Contract().HasUnaryQuery)
	if err != nil {
		return err
	}
	var encoded []byte
	if *archiveURL != "" {
		label, err := pluginpackage.ReadLabel(context.Background(), *source)
		if err != nil {
			return err
		}
		osName, arch := releasePlatform(release.Manifest)
		entry := releasecatalog.Entry{Package: release.Manifest.Package, Version: release.Manifest.Version,
			Title: label.Title, LocalizedTitles: label.LocalizedTitles,
			Description: label.Description, LocalizedDescriptions: label.LocalizedDescriptions,
			Digest: release.Digest, ArchiveURL: *archiveURL, ArchiveSHA256: hash.Digest(),
			OS: osName, Arch: arch}
		if err := entry.Validate(); err != nil {
			return fmt.Errorf("pluginpack: catalog entry: %w", err)
		}
		encoded, err = json.Marshal(entry)
	} else {
		encoded, err = json.Marshal(struct {
			Package string `json:"package"`
			Version string `json:"version"`
			Release string `json:"release"`
		}{release.Manifest.Package, release.Manifest.Version, release.Digest.String()})
	}
	if err != nil {
		return err
	}
	if out != nil {
		if err := out.publish(); err != nil {
			return err
		}
	}
	_, err = output.Write(append(encoded, '\n'))
	return err
}

func releasePlatform(manifest distribution.Manifest) (string, string) {
	for _, unit := range manifest.Units {
		for _, variant := range unit.Variants {
			if variant.Runtime == nil {
				return variant.OS, variant.Arch
			}
		}
	}
	return "", ""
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
