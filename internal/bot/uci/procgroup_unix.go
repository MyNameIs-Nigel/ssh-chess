//go:build unix

package uci

import (
	"os/exec"
	"syscall"
)

// isolate puts the child in its own process group.
//
// Stockfish is a single process today, but an engine binary that spawns
// helpers would leave orphans behind when only its own pid is killed. A
// process group makes "kill the engine" mean the whole engine.
func isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killGroup kills the child's whole process group.
func killGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pid := cmd.Process.Pid
	// Negative pid means the process group. If the group is gone — the usual
	// case, because the engine has already exited — fall back to the process.
	if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil {
		_ = cmd.Process.Kill()
	}
}
