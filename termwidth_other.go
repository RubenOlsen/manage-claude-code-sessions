//go:build !darwin && !linux

// ABOUTME: Terminal width stub for platforms without the ioctl: always reports unknown.
// ABOUTME: terminalWidth then falls back to COLUMNS or no truncation.
package main

func ioctlWidth(fd uintptr) int { return 0 }
