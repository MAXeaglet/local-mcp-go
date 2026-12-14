//go:build !windows

package core

import "context"

// RunHiddenCommand is only used on Windows; non-Windows falls back to standard exec.
func RunHiddenCommand(_ context.Context, _ string, _ []string, _ string, _ []string) (stdout, stderr string, exitCode int, timedOut bool, used bool) {
	return "", "", 0, false, false
}
