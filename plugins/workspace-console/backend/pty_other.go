//go:build !darwin && !linux

package main

import (
	"errors"
	"os"
	"os/exec"
)

func startPTY(*exec.Cmd, int, int) (*os.File, func() error, error) {
	return nil, nil, errors.New("interactive terminals require a macOS or Linux Runtime")
}

func foregroundPTY(*os.File) (int, error) {
	return 0, errors.New("interactive terminals require a macOS or Linux Runtime")
}

func resizePTY(*os.File, int, int) error {
	return errors.New("interactive terminals require a macOS or Linux Runtime")
}
