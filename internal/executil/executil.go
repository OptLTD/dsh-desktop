package executil

import "os/exec"

// HideConsole prevents a console window from flashing on Windows GUI apps.
func HideConsole(cmd *exec.Cmd) {
	hideConsole(cmd)
}

// PrepareChild configures a sidecar process: hidden console and its own process group.
func PrepareChild(cmd *exec.Cmd) {
	prepareChild(cmd)
}

// KillTree terminates the process and any children it spawned (npx → node).
func KillTree(cmd *exec.Cmd) {
	killTree(cmd)
}
