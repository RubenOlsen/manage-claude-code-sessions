//go:build darwin || linux

// ABOUTME: Reads the terminal width in columns with the TIOCGWINSZ ioctl (darwin and linux).
// ABOUTME: Returns 0 when the descriptor is not a terminal.
package main

import (
	"syscall"
	"unsafe"
)

// ioctlWidth returns the column count of the terminal on fd, or 0.
func ioctlWidth(fd uintptr) int {
	var ws struct{ Row, Col, X, Y uint16 }
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&ws)))
	if errno != 0 {
		return 0
	}
	return int(ws.Col)
}
