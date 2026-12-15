//go:build windows

package core

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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
	hiddenSpawnMu        sync.Mutex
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

// HiddenProcess represents a running process launched on the dedicated hidden Windows desktop.
type HiddenProcess struct {
	Stdin  io.WriteCloser
	Stdout io.ReadCloser
	Stderr io.ReadCloser

	mu      sync.Mutex
	proc    syscall.Handle
	closed  bool
	waitCh  chan struct{}
	exitErr error
	code    int
}

// Wait blocks until the process exits and returns its exit code.
func (p *HiddenProcess) Wait() (int, error) {
	<-p.waitCh
	return p.code, p.exitErr
}

// Kill forcibly terminates the process.
func (p *HiddenProcess) Kill() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.proc == 0 {
		return nil
	}
	return syscall.TerminateProcess(p.proc, 1)
}

// StartHiddenProcess launches exe with argv on a dedicated hidden Windows desktop so neither
// the process nor any grandchild can show a window or flash on the user's desktop.
func StartHiddenProcess(exe string, argv []string, cwd string, env []string, withStdin bool) (*HiddenProcess, bool, error) {
	deskPtr := ensureHiddenDesktop()
	if deskPtr == nil {
		return nil, false, nil
	}

	lookupTarget := exe
	if cwd != "" && !filepath.IsAbs(exe) && strings.ContainsAny(exe, `/\`) {
		lookupTarget = filepath.Join(cwd, exe)
	}
	resolvedExe, err := exec.LookPath(lookupTarget)
	if err != nil {
		return nil, true, err
	}

	appPtr, err := syscall.UTF16PtrFromString(resolvedExe)
	if err != nil {
		return nil, true, err
	}
	cmdLinePtr, err := syscall.UTF16PtrFromString(buildCommandLine(resolvedExe, argv))
	if err != nil {
		return nil, true, err
	}
	var cwdPtr *uint16
	if cwd != "" {
		cwdPtr, err = syscall.UTF16PtrFromString(cwd)
		if err != nil {
			return nil, true, err
		}
	}

	var stdinChild *os.File
	var stdinParent *os.File
	if withStdin {
		stdinChild, stdinParent, err = os.Pipe()
		if err != nil {
			return nil, true, err
		}
	} else {
		stdinChild, err = os.Open(os.DevNull)
		if err != nil {
			return nil, true, err
		}
	}

	outR, outW, err := os.Pipe()
	if err != nil {
		_ = stdinChild.Close()
		if stdinParent != nil {
			_ = stdinParent.Close()
		}
		return nil, true, err
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		_ = stdinChild.Close()
		if stdinParent != nil {
			_ = stdinParent.Close()
		}
		_ = outR.Close()
		_ = outW.Close()
		return nil, true, err
	}

	envBlock := buildEnvBlock(env)
	flags := uint32(createNoWindow | createUnicodeEnv)

	// Serialize inheritable pipe marking + CreateProcess so concurrent spawns
	// cannot inherit each other's stdout/stderr write handles and block pipe EOF.
	hiddenSpawnMu.Lock()
	_ = syscall.SetHandleInformation(syscall.Handle(stdinChild.Fd()), syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT)
	_ = syscall.SetHandleInformation(syscall.Handle(outW.Fd()), syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT)
	_ = syscall.SetHandleInformation(syscall.Handle(errW.Fd()), syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT)

	si := &syscall.StartupInfo{
		Cb:         uint32(unsafe.Sizeof(syscall.StartupInfo{})),
		Desktop:    deskPtr,
		Flags:      startfUseShowWindow | startfUseStdHandles,
		ShowWindow: swHide,
		StdInput:   syscall.Handle(stdinChild.Fd()),
		StdOutput:  syscall.Handle(outW.Fd()),
		StdErr:     syscall.Handle(errW.Fd()),
	}
	var pi syscall.ProcessInformation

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
	_ = stdinChild.Close()
	_ = outW.Close()
	_ = errW.Close()
	hiddenSpawnMu.Unlock()

	if err != nil {
		if stdinParent != nil {
			_ = stdinParent.Close()
		}
		_ = outR.Close()
		_ = errR.Close()
		return nil, true, err
	}

	_ = syscall.CloseHandle(pi.Thread)

	hp := &HiddenProcess{
		Stdin:  stdinParent,
		Stdout: outR,
		Stderr: errR,
		proc:   pi.Process,
		waitCh: make(chan struct{}),
	}
	go func() {
		_, _ = syscall.WaitForSingleObject(pi.Process, syscall.INFINITE)
		var code uint32
		if err := syscall.GetExitCodeProcess(pi.Process, &code); err == nil && code != stillActiveExitCode {
			hp.code = int(code)
			if hp.code != 0 {
				hp.exitErr = fmt.Errorf("exit status %d", hp.code)
			}
		}
		hp.mu.Lock()
		hp.closed = true
		_ = syscall.CloseHandle(hp.proc)
		hp.proc = 0
		hp.mu.Unlock()
		close(hp.waitCh)
	}()

	return hp, true, nil
}

// RunHiddenCommand executes exe with argv on a dedicated hidden Windows desktop so neither
// the process nor any grandchild (including Start-Process, cmd /c start, or Process.Start)
// can ever show a window or flash on the user's desktop.
func RunHiddenCommand(ctx context.Context, exe string, argv []string, cwd string, env []string) (stdout, stderr string, exitCode int, timedOut bool, used bool) {
	hp, ok, err := StartHiddenProcess(exe, argv, cwd, env, false)
	if !ok {
		return "", "", 0, false, false
	}
	if err != nil {
		return "", err.Error(), 1, false, true
	}

	var outBuf, errBuf bytes.Buffer
	ioDone := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(&outBuf, hp.Stdout)
		ioDone <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(&errBuf, hp.Stderr)
		ioDone <- struct{}{}
	}()

	select {
	case <-hp.waitCh:
	case <-ctx.Done():
		_ = hp.Kill()
		<-hp.waitCh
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
			_ = hp.Stdout.Close()
			_ = hp.Stderr.Close()
			for drained < 2 {
				<-ioDone
				drained++
			}
		}
	}
	_ = hp.Stdout.Close()
	_ = hp.Stderr.Close()

	if timedOut {
		exitCode = 124
	} else {
		exitCode = hp.code
	}

	return outBuf.String(), errBuf.String(), exitCode, timedOut, true
}
