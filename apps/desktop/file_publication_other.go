//go:build !darwin

package main

import "os"

func (f *exportFile) publishNew() error {
	return os.Link(f.stagingPath, f.destination)
}
