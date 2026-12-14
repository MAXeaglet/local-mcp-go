//go:build !windows

package tray

import "context"

// Config configures the system tray (Windows native implementation; no-op wait on other OS).
type Config struct {
	Tooltip         string
	AdminURL        func() string
	WorkbenchURL    func() string
	ConnectorMcpURL func() string
	OnQuit          func()
}

// Run blocks until ctx is canceled on non-Windows platforms.
func Run(ctx context.Context, _ Config) {
	<-ctx.Done()
}
