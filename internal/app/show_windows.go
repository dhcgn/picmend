package app

import (
	"os/exec"
	"syscall"
)

// showInFolder opens Explorer with the file selected.
func showInFolder(path string) error {
	cmd := exec.Command("explorer.exe")
	// Explorer needs its own way of quoting. File names cannot contain quotes on Windows.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	return cmd.Start()
}
