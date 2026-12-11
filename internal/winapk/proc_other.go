//go:build !windows

package winapk

import "os/exec"

func hideConsole(*exec.Cmd)        {}
func hasVisibleAppWindow(int) bool { return false }
func closeAppWindows(int) bool     { return false }
func focusAppWindow(int) bool      { return false }

// HasVCRedist reports true on non-Windows hosts (only checked on Windows ARM64).
func HasVCRedist() bool { return true }
