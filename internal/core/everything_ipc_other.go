//go:build !windows

package core

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// QueryEverything uses Spotlight mdfind on macOS; returns false on Linux.
func QueryEverything(ctx context.Context, rootDir, query string, maxResults int) ([]string, bool) {
	if runtime.GOOS != "darwin" || query == "" {
		return nil, false
	}
	tctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	args := []string{}
	if rootDir != "" {
		args = append(args, "-onlyin", rootDir)
	}
	args = append(args, "-name", query)
	out, err := exec.CommandContext(tctx, "mdfind", args...).Output()
	if err != nil {
		return nil, false
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	res := make([]string, 0, len(lines))
	for _, l := range lines {
		p := strings.TrimSpace(l)
		if p != "" {
			res = append(res, p)
			if maxResults > 0 && len(res) >= maxResults {
				break
			}
		}
	}
	return res, true
}
