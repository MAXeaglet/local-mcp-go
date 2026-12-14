//go:build windows

package core

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	genericAllDesktop   = 0x10000000
	createUnicodeEnv    = 0x00000400
	startfUseShowWindow = 0x00000001
	startfUseStdHandles = 0x00000100
	swHide              = 0
	hiddenDesktopName   = "LocalMCPHidden"
	stillActiveExitCode = 259
)

var (
	hiddenUser32         = syscall.NewLazyDLL("user32.dll")
	procCreateDesktopW   = hiddenUser32.NewProc("CreateDesktopW")
	hiddenDesktopOnce    sync.Once
	hiddenDesktopHandle  uintptr
	hiddenDesktopNamePtr *uint16
)

func ensureHiddenDesktop() *uint16 {
	hiddenDesktopOnce.Do(func() {
		namePtr, err := syscall.UTF16PtrFromString(hiddenDesktopName)
		if err != nil {
			return
		}
		h, _, _ := procCreateDesktopW.Call(
			uintptr(unsafe.Pointer(namePtr)),
			0,
			0,
			0,
			genericAllDesktop,
			0,
		)
		if h != 0 {
			hiddenDesktopHandle = h
			hiddenDesktopNamePtr = namePtr
		}
	})
	return hiddenDesktopNamePtr
}

func buildCommandLine(exe string, argv []string) string {
	var b strings.Builder
	b.WriteString(syscall.EscapeArg(exe))
	for _, a := range argv {
		b.WriteByte(' ')
		b.WriteString(syscall.EscapeArg(a))
	}
	return b.String()
}

func buildEnvBlock(env []string) *uint16 {
	if len(env) == 0 {
		return nil
	}
	var block []uint16
	for _, kv := range env {
		if kv == "" {
			continue
		}
		block = append(block, utf16.Encode([]rune(kv))...)
		block = append(block, 0)
	}
	block = append(block, 0)
	return &block[0]
}

// RunHiddenCommand executes exe with argv on a dedicated hidden Windows desktop so neither
// the process nor any grandchild (including Start-Process, cmd /c start, or Process.Start)
// can ever show a window or flash on the user's desktop.
func RunHiddenCommand(ctx context.Context, exe string, argv []string, cwd string, env []string) (stdout, stderr string, exitCode int, timedOut bool, used bool) {
	deskPtr := ensureHiddenDesktop()
	if deskPtr == nil {
		return "", "", 0, false, false
	}

	resolvedExe, err := exec.LookPath(exe)
	if err != nil {
		return "", err.Error(), 1, false, true
	}

	appPtr, err := syscall.UTF16PtrFromString(resolvedExe)
	if err != nil {
		return "", err.Error(), 1, false, true
	}
	cmdLinePtr, err := syscall.UTF16PtrFromString(buildCommandLine(resolvedExe, argv))
	if err != nil {
		return "", err.Error(), 1, false, true
	}
	var cwdPtr *uint16
	if cwd != "" {
		cwdPtr, err = syscall.UTF16PtrFromString(cwd)
		if err != nil {
			return "", err.Error(), 1, false, true
		}
	}

	stdinFile, err := os.Open(os.DevNull)
	if err != nil {
		return "", err.Error(), 1, false, true
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		_ = stdinFile.Close()
		return "", err.Error(), 1, false, true
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		_ = stdinFile.Close()
		_ = outR.Close()
		_ = outW.Close()
		return "", err.Error(), 1, false, true
	}

	_ = syscall.SetHandleInformation(syscall.Handle(stdinFile.Fd()), syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT)
	_ = syscall.SetHandleInformation(syscall.Handle(outW.Fd()), syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT)
	_ = syscall.SetHandleInformation(syscall.Handle(errW.Fd()), syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT)

	si := &syscall.StartupInfo{
		Cb:         uint32(unsafe.Sizeof(syscall.StartupInfo{})),
		Desktop:    deskPtr,
		Flags:      startfUseShowWindow | startfUseStdHandles,
		ShowWindow: swHide,
		StdInput:   syscall.Handle(stdinFile.Fd()),
		StdOutput:  syscall.Handle(outW.Fd()),
		StdErr:     syscall.Handle(errW.Fd()),
	}
	var pi syscall.ProcessInformation

	envBlock := buildEnvBlock(env)
	flags := uint32(createNoWindow | createUnicodeEnv)

	err = syscall.CreateProcess(
		appPtr,
		cmdLinePtr,
		nil,
		nil,
		true,
		flags,
		envBlock,
		cwdPtr,
		si,
		&pi,
	)

	// Close child-side handles in parent immediately so pipe EOF triggers when child exits.
	_ = stdinFile.Close()
	_ = outW.Close()
	_ = errW.Close()

	if err != nil {
		_ = outR.Close()
		_ = errR.Close()
		return "", err.Error(), 1, false, true
	}

	_ = syscall.CloseHandle(pi.Thread)
	defer syscall.CloseHandle(pi.Process)

	var outBuf, errBuf bytes.Buffer
	ioDone := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(&outBuf, outR)
		ioDone <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(&errBuf, errR)
		ioDone <- struct{}{}
	}()

	waitDone := make(chan struct{})
	go func() {
		_, _ = syscall.WaitForSingleObject(pi.Process, syscall.INFINITE)
		close(waitDone)
	}()

	select {
	case <-waitDone:
	case <-ctx.Done():
		_ = syscall.TerminateProcess(pi.Process, 1)
		<-waitDone
		if ctx.Err() == context.DeadlineExceeded {
			timedOut = true
		}
	}

	// Wait briefly for stdout/stderr pipes to drain; if a detached grandchild inherited them, close read ends.
	drained := 0
	drainTimer := time.NewTimer(250 * time.Millisecond)
	defer drainTimer.Stop()
	for drained < 2 {
		select {
		case <-ioDone:
			drained++
		case <-drainTimer.C:
			_ = outR.Close()
			_ = errR.Close()
			for drained < 2 {
				<-ioDone
				drained++
			}
		}
	}
	_ = outR.Close()
	_ = errR.Close()

	if timedOut {
		exitCode = 124
	} else {
		var code uint32
		if err := syscall.GetExitCodeProcess(pi.Process, &code); err == nil && code != stillActiveExitCode {
			exitCode = int(code)
		}
	}

	return outBuf.String(), errBuf.String(), exitCode, timedOut, true
}
