package localruntime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Distribution struct {
	directory string
}

func CurrentDistribution() (Distribution, string, error) {
	executable, err := os.Executable()
	if err != nil {
		return Distribution{}, "", fmt.Errorf("runtime distribution: locate executable: %w", err)
	}
	path, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return Distribution{}, "", fmt.Errorf("runtime distribution: resolve executable: %w", err)
	}
	return Distribution{directory: filepath.Dir(path)}, path, nil
}

func DistributionAt(directory string) (Distribution, error) {
	if !filepath.IsAbs(directory) {
		return Distribution{}, errors.New("runtime distribution: directory must be absolute")
	}
	path, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return Distribution{}, fmt.Errorf("runtime distribution: resolve directory: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return Distribution{}, fmt.Errorf("runtime distribution: inspect directory: %w", err)
	}
	if !info.IsDir() {
		return Distribution{}, errors.New("runtime distribution: expected a directory")
	}
	return Distribution{directory: path}, nil
}

func (d Distribution) Directory() string { return d.directory }

func (d Distribution) PluginDirectory() string { return filepath.Join(d.directory, "plugins") }

func (d Distribution) RunnerExecutable() string { return filepath.Join(d.directory, "frame-runner") }

func (d Distribution) WorktreeWriterExecutable() string {
	return filepath.Join(d.directory, "flame-worktree-writer")
}
