//go:build windows

package core

import (
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	swShowNormal             = 1
	swShow                   = 5
	swRestore                = 9
	createNewConsole         = 0x00000010
	createUnicodeEnvironment = 0x00000400
	stdInputHandle           = ^uintptr(10 - 1)
	stdOutputHandle          = ^uintptr(11 - 1)
	stdErrorHandle           = ^uintptr(12 - 1)
)

var (
	consoleKernel32          = syscall.NewLazyDLL("kernel32.dll")
	consoleUser32            = syscall.NewLazyDLL("user32.dll")
	procGetConsoleWindow     = consoleKernel32.NewProc("GetConsoleWindow")
	procAllocConsole         = consoleKernel32.NewProc("AllocConsole")
	procSetStdHandle         = consoleKernel32.NewProc("SetStdHandle")
	procShowWindow           = consoleUser32.NewProc("ShowWindow")
	procIsWindowVisible      = consoleUser32.NewProc("IsWindowVisible")
	procIsIconic             = consoleUser32.NewProc("IsIconic")
	procSetForegroundConsole = consoleUser32.NewProc("SetForegroundWindow")

	windowHookMu sync.RWMutex
	windowHookFn func(hidden bool)
)

// SetWindowVisibilityHook registers the process-level callback invoked when HideWindow changes from /admin.
func SetWindowVisibilityHook(fn func(hidden bool)) {
	windowHookMu.Lock()
	windowHookFn = fn
	windowHookMu.Unlock()
}

// ApplyConsoleWindowHidden invokes the registered console window visibility hook if configured.
func ApplyConsoleWindowHidden(hidden bool) {
	windowHookMu.RLock()
	fn := windowHookFn
	windowHookMu.RUnlock()
	if fn != nil {
		fn(hidden)
	}
}

// IsConsoleWindowVisible reports whether the current process has a visible Windows console window.
func IsConsoleWindowVisible() bool {
	hwnd, _, _ := procGetConsoleWindow.Call()
	if hwnd == 0 {
		return false
	}
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	return vis != 0
}

// SetConsoleWindowVisible shows or hides the current process's Windows console window.
// When showing a process that was started without a console (e.g. CREATE_NO_WINDOW),
// it allocates a console on demand and rebinds standard handles.
// Returns (visible, allocated).
func SetConsoleWindowVisible(visible bool) (bool, bool) {
	hwnd, _, _ := procGetConsoleWindow.Call()
	allocated := false
	if !visible {
		if hwnd != 0 {
			procShowWindow.Call(hwnd, swHide)
		}
		return false, false
	}
	if hwnd == 0 {
		if ret, _, _ := procAllocConsole.Call(); ret != 0 {
			allocated = true
			if out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
				os.Stdout = out
				os.Stderr = out
				procSetStdHandle.Call(stdOutputHandle, out.Fd())
				procSetStdHandle.Call(stdErrorHandle, out.Fd())
			}
			if in, err := os.OpenFile("CONIN$", os.O_RDWR, 0); err == nil {
				os.Stdin = in
				procSetStdHandle.Call(stdInputHandle, in.Fd())
			}
			hwnd, _, _ = procGetConsoleWindow.Call()
		}
	}
	if hwnd == 0 {
		return false, allocated
	}
	iconic, _, _ := procIsIconic.Call(hwnd)
	if iconic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	} else {
		procShowWindow.Call(hwnd, swShow)
	}
	procSetForegroundConsole.Call(hwnd)
	return true, allocated
}

// StartRestartProcess launches the replacement LocalMCP process on restart / self-update.
// When hideWindow is false, it creates a fresh visible console window with default console stdio
// so the restarted process always displays its window normally instead of disappearing.
func StartRestartProcess(exe string, args []string, workDir string, env []string, hideWindow bool) (int, error) {
	if hideWindow {
		c := HideWindow(exec.Command(exe, args...))
		c.Dir = workDir
		c.Env = env
		if err := c.Start(); err != nil {
			return 0, err
		}
		return c.Process.Pid, nil
	}

	appName, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return 0, err
	}
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, syscall.EscapeArg(exe))
	for _, a := range args {
		parts = append(parts, syscall.EscapeArg(a))
	}
	cmdUTF16, err := syscall.UTF16FromString(strings.Join(parts, " "))
	if err != nil {
		return 0, err
	}

	var dirPtr *uint16
	if workDir != "" {
		dirPtr, err = syscall.UTF16PtrFromString(workDir)
		if err != nil {
			return 0, err
		}
	}

	flags := uint32(createNewConsole)
	var envPtr *uint16
	if len(env) > 0 {
		var block []uint16
		for _, kv := range env {
			if kv == "" {
				continue
			}
			block = append(block, utf16.Encode([]rune(kv))...)
			block = append(block, 0)
		}
		if len(block) > 0 {
			block = append(block, 0)
			envPtr = &block[0]
			flags |= createUnicodeEnvironment
		}
	}

	si := &syscall.StartupInfo{
		Cb:         uint32(unsafe.Sizeof(syscall.StartupInfo{})),
		Flags:      startfUseShowWindow,
		ShowWindow: swShowNormal,
	}
	var pi syscall.ProcessInformation
	if err := syscall.CreateProcess(appName, &cmdUTF16[0], nil, nil, false, flags, envPtr, dirPtr, si, &pi); err != nil {
		return 0, err
	}
	_ = syscall.CloseHandle(pi.Thread)
	_ = syscall.CloseHandle(pi.Process)
	return int(pi.ProcessId), nil
}
