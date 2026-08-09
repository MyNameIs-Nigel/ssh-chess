//go:build !unix

package uci

import "os/exec"

// The fleet deploys on Linux; these exist so the package still builds on a
// developer's other machine. Killing the process alone is the best available.
func isolate(cmd *exec.Cmd) {}

func killGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
}
