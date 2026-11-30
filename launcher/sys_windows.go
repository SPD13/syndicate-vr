//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// hideWindow: the programs are console programs; no console window for
// them (their output goes to the logs).
func hideWindow(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow, HideWindow: true}
}

// revealFile shows a file selected in Explorer.
func revealFile(path string) error {
	return exec.Command("explorer", "/select,", path).Start()
}
