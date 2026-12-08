//go:build darwin || linux

package main

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

func startPTY(cmd *exec.Cmd, columns, rows uint16) (*os.File, error) {
	master, slave, err := pty.Open()
	if err != nil {
		return nil, err
	}
	defer slave.Close()

	// Register a nonblocking descriptor with Go so closing the view interrupts
	// reads and an unresponsive foreground program cannot block keyboard input.
	fd, err := unix.FcntlInt(master.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	err = errors.Join(err, master.Close())
	if err != nil {
		if fd >= 0 {
			_ = unix.Close(fd)
		}
		return nil, err
	}
	if err := unix.SetNonblock(fd, true); err != nil {
		return nil, errors.Join(err, unix.Close(fd))
	}
	device := os.NewFile(uintptr(fd), "workspace terminal")
	if err := resizePTY(device, columns, rows); err != nil {
		return nil, errors.Join(err, device.Close())
	}
	if err := device.SetWriteDeadline(time.Time{}); err != nil {
		return nil, errors.Join(err, device.Close())
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		return nil, errors.Join(err, device.Close())
	}
	return device, nil
}

func resizePTY(device *os.File, columns, rows uint16) error {
	conn, err := device.SyscallConn()
	if err != nil {
		return err
	}
	var resizeErr error
	controlErr := conn.Control(func(fd uintptr) {
		resizeErr = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &unix.Winsize{Col: columns, Row: rows})
	})
	return errors.Join(controlErr, resizeErr)
}
