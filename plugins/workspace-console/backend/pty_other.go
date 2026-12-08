//go:build !darwin && !linux

package main

import (
	"errors"
	"os"
	"os/exec"
)

func startPTY(*exec.Cmd, uint16, uint16) (*os.File, error) {
	return nil, errors.New("interactive terminals require a macOS or Linux Runtime")
}

func resizePTY(*os.File, uint16, uint16) error {
	return errors.New("interactive terminals require a macOS or Linux Runtime")
}
