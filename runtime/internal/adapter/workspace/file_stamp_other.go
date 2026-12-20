//go:build !darwin && !linux

package workspace

import "os"

func fileStamp(info os.FileInfo) string { return info.Name() }
