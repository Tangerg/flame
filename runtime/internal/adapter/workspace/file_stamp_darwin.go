package workspace

import (
	"fmt"
	"os"
	"syscall"
)

func fileStamp(info os.FileInfo) string {
	stat := info.Sys().(*syscall.Stat_t)
	change := stat.Ctimespec
	return fmt.Sprintf("%x:%x:%d:%d", stat.Dev, stat.Ino, change.Sec, change.Nsec)
}
