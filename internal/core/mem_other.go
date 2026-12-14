//go:build !windows

package core

import (
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
)

var (
	lastMemoryReclaimUnixNano atomic.Int64
	memCleanupMu              sync.Mutex
	memCleanupHooks           []func()
)

// RegisterMemoryCleanup registers a callback invoked before GC during ReclaimOSMemory to drop idle buffers.
func RegisterMemoryCleanup(fn func()) {
	if fn == nil {
		return
	}
	memCleanupMu.Lock()
	memCleanupHooks = append(memCleanupHooks, fn)
	memCleanupMu.Unlock()
}

// ConfigureMemoryProfile tunes Go's GC and soft memory limit for minimal resident footprint
// unless explicitly overridden by GOGC / GOMEMLIMIT environment variables.
func ConfigureMemoryProfile() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(35)
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(8 << 20)
	}
}

// ReclaimOSMemory returns idle Go heap spans to the OS.
func ReclaimOSMemory() {
	now := time.Now().UnixNano()
	prev := lastMemoryReclaimUnixNano.Load()
	if prev > 0 && now-prev < int64(2*time.Second) {
		return
	}
	if !lastMemoryReclaimUnixNano.CompareAndSwap(prev, now) {
		return
	}
	memCleanupMu.Lock()
	hooks := append([]func(){}, memCleanupHooks...)
	memCleanupMu.Unlock()
	for _, fn := range hooks {
		fn()
	}
	runtime.GC()
	debug.FreeOSMemory()
}
