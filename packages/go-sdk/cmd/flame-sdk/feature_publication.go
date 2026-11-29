package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
)

type featureUpdate struct {
	target      string
	directory   string
	replacement string
	backup      string
}

func publishFeatureArtifacts(artifacts []featureArtifact) (err error) {
	targets := make(map[string]struct{}, len(artifacts))
	updates := make([]featureUpdate, 0, len(artifacts))
	defer func() {
		for _, update := range updates {
			if update.directory != "" {
				err = errors.Join(err, os.RemoveAll(update.directory))
			}
		}
	}()
	for _, artifact := range artifacts {
		update, err := prepareFeatureUpdate(artifact, targets)
		if err != nil {
			return err
		}
		updates = append(updates, update)
	}
	for index, update := range updates {
		if err = os.Rename(update.replacement, update.target); err == nil {
			continue
		}
		for prior := index - 1; prior >= 0; prior-- {
			previous := &updates[prior]
			if restoreErr := previous.restore(); restoreErr != nil {
				err = errors.Join(err, fmt.Errorf("feature contracts: restore %s using %s: %w", previous.target, previous.directory, restoreErr))
				previous.directory = ""
			}
		}
		return err
	}
	return nil
}

func prepareFeatureUpdate(output featureArtifact, targets map[string]struct{}) (_ featureUpdate, err error) {
	body, err := os.ReadFile(output.source)
	if err != nil {
		return featureUpdate{}, err
	}
	target, err := filepath.Abs(output.target)
	if err != nil {
		return featureUpdate{}, err
	}
	directory := filepath.Dir(target)
	if err := os.MkdirAll(directory, filesystem.SharedDirectoryMode); err != nil {
		return featureUpdate{}, err
	}
	directory, err = filepath.EvalSymlinks(directory)
	if err != nil {
		return featureUpdate{}, err
	}
	target = filepath.Join(directory, filepath.Base(target))
	if _, duplicate := targets[target]; duplicate {
		return featureUpdate{}, fmt.Errorf("feature contracts: duplicate output %s", target)
	}
	targets[target] = struct{}{}
	info, err := os.Lstat(target)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return featureUpdate{}, err
	}
	if info != nil && !info.Mode().IsRegular() {
		return featureUpdate{}, fmt.Errorf("feature contracts: output is not a regular file: %s", target)
	}

	// A same-directory stage permits replacement even when destinations span volumes.
	stage, err := os.MkdirTemp(directory, ".flame-feature-*")
	if err != nil {
		return featureUpdate{}, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(stage))
		}
	}()
	update := featureUpdate{target: target, directory: stage, replacement: filepath.Join(stage, "replacement")}
	if err := os.WriteFile(update.replacement, body, filesystem.SharedFileMode); err != nil {
		return featureUpdate{}, err
	}
	if info == nil {
		return update, nil
	}

	previous, err := os.ReadFile(target)
	if err != nil {
		return featureUpdate{}, err
	}
	update.backup = filepath.Join(stage, "previous")
	mode := info.Mode().Perm()
	if err := os.WriteFile(update.backup, previous, filesystem.PrivateFileMode); err != nil {
		return featureUpdate{}, err
	}
	for _, file := range []string{update.replacement, update.backup} {
		if err := os.Chmod(file, mode); err != nil {
			return featureUpdate{}, err
		}
	}
	return update, nil
}

func (u featureUpdate) restore() error {
	if u.backup == "" {
		return os.Remove(u.target)
	}
	return os.Rename(u.backup, u.target)
}
