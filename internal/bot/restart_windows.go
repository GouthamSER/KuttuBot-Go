//go:build windows

package bot

import "os"

// Restart exits; run the bot under a supervisor on Windows.
func Restart() { os.Exit(0) }
