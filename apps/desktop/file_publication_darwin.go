package main

import "golang.org/x/sys/unix"

func (f *exportFile) publishNew() error {
	if err := unix.RenamexNp(f.stagingPath, f.destination, unix.RENAME_EXCL); err != nil {
		return err
	}
	f.stagingPath = ""
	return nil
}
