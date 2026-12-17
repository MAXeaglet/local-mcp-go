//go:build !windows

package tray

import "context"

// Config configures the system tray (Windows native implementation; no-op wait on other OS).
type Config struct {
	Tooltip         string
	AdminURL        func() string
	ConnectorMcpURL func() string
	IsWindowVisible     func() bool
	OnToggleWindow      func()
	IsHideTaskWindows   func() bool
	OnToggleTaskWindows func()
	OnQuit              func()
}

// Run blocks until ctx is canceled on non-Windows platforms.
func Run(ctx context.Context, _ Config) {
	<-ctx.Done()
}
