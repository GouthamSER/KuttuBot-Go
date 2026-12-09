//go:build !windows

package bot

import (
	"log"
	"os"
	"syscall"
)

// Restart re-executes the running binary in place (same as Python's os.execv): same PID, same container,
// no platform restart needed. Falls back to exiting when exec fails (the platform then restarts it).
func Restart() {
	exe, err := os.Executable()
	if err != nil {
		exe = os.Args[0]
	}
	if err := syscall.Exec(exe, os.Args, os.Environ()); err != nil {
		log.Printf("exec restart failed: %v, exiting instead", err)
		os.Exit(0)
	}
}
