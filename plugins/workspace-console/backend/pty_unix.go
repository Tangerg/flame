//go:build darwin || linux

package main

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/Tangerg/flame/sdk/go/procgroup"
	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// startPTY also returns what ends the program together with everything that it
// started, to be called once its exit was collected, if not before.
func startPTY(cmd *exec.Cmd, columns, rows int) (*os.File, func() error, error) {
	master, slave, err := pty.Open()
	if err != nil {
		return nil, nil, err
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
		return nil, nil, err
	}
	if err := unix.SetNonblock(fd, true); err != nil {
		return nil, nil, errors.Join(err, unix.Close(fd))
	}
	device := os.NewFile(uintptr(fd), "workspace terminal")
	if err := resizePTY(device, columns, rows); err != nil {
		return nil, nil, errors.Join(err, device.Close())
	}
	if err := device.SetWriteDeadline(time.Time{}); err != nil {
		return nil, nil, errors.Join(err, device.Close())
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	stop := procgroup.Prepare(cmd)
	if err := cmd.Start(); err != nil {
		return nil, nil, errors.Join(err, device.Close())
	}
	return device, stop, nil
}

// foregroundPTY returns the process group that reads the keyboard.
func foregroundPTY(device *os.File) (int, error) {
	conn, err := device.SyscallConn()
	if err != nil {
		return 0, err
	}
	var group int
	var groupErr error
	controlErr := conn.Control(func(fd uintptr) { group, groupErr = unix.IoctlGetInt(int(fd), unix.TIOCGPGRP) })
	return group, errors.Join(controlErr, groupErr)
}

func resizePTY(device *os.File, columns, rows int) error {
	conn, err := device.SyscallConn()
	if err != nil {
		return err
	}
	var resizeErr error
	controlErr := conn.Control(func(fd uintptr) {
		resizeErr = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &unix.Winsize{Col: uint16(columns), Row: uint16(rows)})
	})
	return errors.Join(controlErr, resizeErr)
}
