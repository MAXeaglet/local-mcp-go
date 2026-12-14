package ui

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/ssesweb/local-mcp-go/internal/core"
)

const shellRingCap = 256 * 1024

// ShellSession represents one keep-alive interactive terminal session for Remote Workbench.
type ShellSession struct {
	ID        string    `json:"id"`
	Cwd       string    `json:"cwd"`
	Shell     string    `json:"shell"`
	Status    string    `json:"status"` // "running", "closed"
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	mu     sync.Mutex
	cmd    *exec.Cmd
	hidden *core.HiddenProcess
	stdin  io.WriteCloser
	buf    []byte
	offset int64 // total bytes ever written (monotonic cursor)
}

// ShellManager manages keep-alive interactive shell sessions with 256 KB ring buffers.
type ShellManager struct {
	config *core.RuntimeConfig

	mu       sync.RWMutex
	sessions map[string]*ShellSession
}

// NewShellManager initializes a ShellManager.
func NewShellManager(cfg *core.RuntimeConfig) *ShellManager {
	return &ShellManager{
		config:   cfg,
		sessions: make(map[string]*ShellSession),
	}
}

func randomShellID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "sh_" + hex.EncodeToString(b)
}

func (s *ShellSession) appendOutput(p []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buf = append(s.buf, p...)
	if len(s.buf) > shellRingCap {
		s.buf = append([]byte(nil), s.buf[len(s.buf)-shellRingCap:]...)
	}
	s.offset += int64(len(p))
	s.UpdatedAt = time.Now().UTC()
}

// Open starts a new keep-alive interactive shell in cwd.
func (m *ShellManager) Open(cwd, shellPref string) (*ShellSession, error) {
	if !m.config.State().AllowShell {
		return nil, fmt.Errorf("shell execution is disabled (ALLOW_SHELL=0)")
	}
	resolved, err := m.config.ResolveAllowedPath(cwd, true, "read")
	if err != nil {
		return nil, err
	}
	choice := core.ResolveShell(shellPref, m.config.State().DefaultShell)
	var args []string
	switch choice.Name {
	case "pwsh", "powershell":
		args = []string{"-NoLogo", "-NoProfile"}
	case "cmd":
		args = []string{"/Q"}
	default:
		args = []string{"-i"}
	}
	var (
		cmd    *exec.Cmd
		hidden *core.HiddenProcess
		stdin  io.WriteCloser
		stdout io.ReadCloser
		stderr io.ReadCloser
	)
	if hp, used, herr := core.StartHiddenProcess(choice.Executable, args, resolved, core.ChildEnvironment(), true); used {
		if herr != nil {
			return nil, herr
		}
		hidden = hp
		stdin = hp.Stdin
		stdout = hp.Stdout
		stderr = hp.Stderr
	} else {
		cmd = core.HideWindow(exec.Command(choice.Executable, args...))
		cmd.Dir = resolved
		cmd.Env = core.ChildEnvironment()

		stdin, err = cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		stdout, err = cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		stderr, err = cmd.StderrPipe()
		if err != nil {
			return nil, err
		}
		if err := cmd.Start(); err != nil {
			return nil, err
		}
	}

	sess := &ShellSession{
		ID:        randomShellID(),
		Cwd:       resolved,
		Shell:     choice.Name,
		Status:    "running",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
		cmd:       cmd,
		hidden:    hidden,
		stdin:     stdin,
		buf:       make([]byte, 0, 8192),
	}

	readPipe := func(r io.Reader) {
		tmp := make([]byte, 4096)
		for {
			n, rerr := r.Read(tmp)
			if n > 0 {
				sess.appendOutput(tmp[:n])
			}
			if rerr != nil {
				return
			}
		}
	}
	go readPipe(stdout)
	go readPipe(stderr)
	go func() {
		if hidden != nil {
			_, _ = hidden.Wait()
			_ = stdout.Close()
			_ = stderr.Close()
		} else {
			_ = cmd.Wait()
		}
		sess.mu.Lock()
		sess.Status = "closed"
		sess.UpdatedAt = time.Now().UTC()
		sess.mu.Unlock()
	}()

	m.mu.Lock()
	m.sessions[sess.ID] = sess
	m.mu.Unlock()
	return sess, nil
}

// List returns metadata for all active shell sessions.
func (m *ShellManager) List() []map[string]any {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]map[string]any, 0, len(m.sessions))
	for _, s := range m.sessions {
		s.mu.Lock()
		out = append(out, map[string]any{
			"id":        s.ID,
			"cwd":       s.Cwd,
			"shell":     s.Shell,
			"status":    s.Status,
			"cursor":    s.offset,
			"createdAt": s.CreatedAt.Format(time.RFC3339),
			"updatedAt": s.UpdatedAt.Format(time.RFC3339),
		})
		s.mu.Unlock()
	}
	return out
}

// Output returns incremental output starting at cursor.
func (m *ShellManager) Output(id string, cursor int64) (map[string]any, error) {
	m.mu.RLock()
	s, ok := m.sessions[id]
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("shell session not found: %s", id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	bufStart := s.offset - int64(len(s.buf))
	var chunk []byte
	if cursor <= bufStart {
		chunk = s.buf
	} else if cursor < s.offset {
		chunk = s.buf[cursor-bufStart:]
	}
	return map[string]any{
		"ok":     true,
		"id":     s.ID,
		"status": s.Status,
		"cursor": s.offset,
		"output": string(chunk),
	}, nil
}

// Input writes text to the shell's stdin.
func (m *ShellManager) Input(id, data string) error {
	m.mu.RLock()
	s, ok := m.sessions[id]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("shell session not found: %s", id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Status != "running" || s.stdin == nil {
		return fmt.Errorf("shell session is closed")
	}
	if runtime.GOOS == "windows" && !strings.HasSuffix(data, "\r\n") && strings.HasSuffix(data, "\n") {
		data = strings.TrimSuffix(data, "\n") + "\r\n"
	}
	_, err := io.WriteString(s.stdin, data)
	return err
}

// Interrupt sends Ctrl+C (0x03) to the shell.
func (m *ShellManager) Interrupt(id string) error {
	return m.Input(id, "\x03")
}

// Clear resets the in-memory scrollback buffer of a shell session.
func (m *ShellManager) Clear(id string) error {
	m.mu.RLock()
	s, ok := m.sessions[id]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("shell session not found: %s", id)
	}
	s.mu.Lock()
	s.buf = s.buf[:0]
	s.mu.Unlock()
	return nil
}

// Close terminates and removes a shell session.
func (m *ShellManager) Close(id string) error {
	m.mu.Lock()
	s, ok := m.sessions[id]
	delete(m.sessions, id)
	m.mu.Unlock()
	if !ok {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stdin != nil {
		_ = s.stdin.Close()
	}
	if s.hidden != nil {
		_ = s.hidden.Kill()
	}
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	s.Status = "closed"
	return nil
}

// Complete provides lightweight path completion for a prefix in the shell's cwd.
func (m *ShellManager) Complete(id, prefix string) []string {
	m.mu.RLock()
	s, ok := m.sessions[id]
	m.mu.RUnlock()
	if !ok {
		return nil
	}
	baseDir := s.Cwd
	pattern := filepath.Join(baseDir, prefix+"*")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		rel, _ := filepath.Rel(baseDir, match)
		out = append(out, rel)
		if len(out) >= 20 {
			break
		}
	}
	return out
}
