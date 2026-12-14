//go:build windows

package tools

import (
	"context"
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/ssesweb/local-mcp-go/internal/core"
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	procGetCursorPos = user32.NewProc("GetCursorPos")
	procSetCursorPos = user32.NewProc("SetCursorPos")
	procMouseEvent   = user32.NewProc("mouse_event")
	procKeybdEvent   = user32.NewProc("keybd_event")
)

const (
	mouseEventLeftDown   = 0x0002
	mouseEventLeftUp     = 0x0004
	mouseEventRightDown  = 0x0008
	mouseEventRightUp    = 0x0010
	mouseEventMiddleDown = 0x0020
	mouseEventMiddleUp   = 0x0040
	keyEventKeyUp        = 0x0002
)

type winPoint struct {
	X int32
	Y int32
}

var vkMap = map[string]byte{
	"CTRL": 0x11, "CONTROL": 0x11, "ALT": 0x12, "SHIFT": 0x10, "WIN": 0x5B, "META": 0x5B,
	"ENTER": 0x0D, "RETURN": 0x0D, "TAB": 0x09, "ESC": 0x1B, "ESCAPE": 0x1B,
	"SPACE": 0x20, "BACKSPACE": 0x08, "DELETE": 0x2E, "DEL": 0x2E,
	"UP": 0x26, "DOWN": 0x28, "LEFT": 0x25, "RIGHT": 0x27,
	"HOME": 0x24, "END": 0x23, "PGUP": 0x21, "PGDN": 0x22,
	"F1": 0x70, "F2": 0x71, "F3": 0x72, "F4": 0x73, "F5": 0x74, "F6": 0x75,
	"F7": 0x76, "F8": 0x77, "F9": 0x78, "F10": 0x79, "F11": 0x7A, "F12": 0x7B,
}

func resolveVK(key string) (byte, bool) {
	k := strings.ToUpper(strings.TrimSpace(key))
	if vk, ok := vkMap[k]; ok {
		return vk, true
	}
	if len(k) == 1 {
		ch := k[0]
		if (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
			return ch, true
		}
	}
	return 0, false
}

func buildWindowsGuiTools(cfg *core.RuntimeConfig, auth *core.AuthService) []ToolDef {
	return []ToolDef{
		{
			Name:        "get_cursor_position",
			Description: "Get Windows cursor coordinates.",
			ReadOnly:    true,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Handler: func(_ map[string]any, _ core.AuthContext) core.ToolResult {
				if !cfg.State().AllowGui {
					return core.ErrorResult(fmt.Errorf("GUI tools are disabled (ALLOW_GUI=0)"))
				}
				var pt winPoint
				ret, _, err := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
				if ret == 0 {
					return core.ErrorResult(err)
				}
				return core.JSONResult(map[string]any{"ok": true, "x": pt.X, "y": pt.Y})
			},
		},
		{
			Name:        "move_mouse",
			Description: "Move Windows cursor to (x, y).",
			Destructive: true,
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"x", "y"},
				"properties": map[string]any{
					"x":           map[string]any{"type": "integer"},
					"y":           map[string]any{"type": "integer"},
					"control_pin": map[string]any{"type": "string"},
				},
			},
			Handler: func(args map[string]any, authCtx core.AuthContext) core.ToolResult {
				if !cfg.State().AllowGui {
					return core.ErrorResult(fmt.Errorf("GUI tools are disabled (ALLOW_GUI=0)"))
				}
				if err := auth.VerifyControlPin(authCtx, strArg(args, "control_pin")); err != nil {
					return core.ErrorResult(err)
				}
				x, y := intArg(args, "x", 0), intArg(args, "y", 0)
				_, _, _ = procSetCursorPos.Call(uintptr(int32(x)), uintptr(int32(y)))
				return core.JSONResult(map[string]any{"ok": true, "x": x, "y": y})
			},
		},
		{
			Name:        "mouse_click",
			Description: "Click Windows screen coordinates (x, y).",
			Destructive: true,
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"x", "y"},
				"properties": map[string]any{
					"x":           map[string]any{"type": "integer"},
					"y":           map[string]any{"type": "integer"},
					"button":      map[string]any{"type": "string", "enum": []string{"left", "right", "middle"}},
					"clicks":      map[string]any{"type": "integer", "minimum": 1, "maximum": 3},
					"control_pin": map[string]any{"type": "string"},
				},
			},
			Handler: func(args map[string]any, authCtx core.AuthContext) core.ToolResult {
				if !cfg.State().AllowGui {
					return core.ErrorResult(fmt.Errorf("GUI tools are disabled (ALLOW_GUI=0)"))
				}
				if err := auth.VerifyControlPin(authCtx, strArg(args, "control_pin")); err != nil {
					return core.ErrorResult(err)
				}
				x, y := intArg(args, "x", 0), intArg(args, "y", 0)
				btn := strArg(args, "button")
				if btn == "" {
					btn = "left"
				}
				clicks := intArg(args, "clicks", 1)
				if clicks < 1 {
					clicks = 1
				}
				if clicks > 3 {
					clicks = 3
				}
				var down, up uintptr = mouseEventLeftDown, mouseEventLeftUp
				if btn == "right" {
					down, up = mouseEventRightDown, mouseEventRightUp
				} else if btn == "middle" {
					down, up = mouseEventMiddleDown, mouseEventMiddleUp
				}
				_, _, _ = procSetCursorPos.Call(uintptr(int32(x)), uintptr(int32(y)))
				for i := 0; i < clicks; i++ {
					_, _, _ = procMouseEvent.Call(down, 0, 0, 0, 0)
					time.Sleep(25 * time.Millisecond)
					_, _, _ = procMouseEvent.Call(up, 0, 0, 0, 0)
					if i+1 < clicks {
						time.Sleep(60 * time.Millisecond)
					}
				}
				return core.JSONResult(map[string]any{"ok": true, "x": x, "y": y, "button": btn, "clicks": clicks})
			},
		},
		{
			Name:        "press_keys",
			Description: "Send key chord to active Windows window (such as ['CTRL','L']).",
			Destructive: true,
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"keys"},
				"properties": map[string]any{
					"keys":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 1},
					"holdMs":      map[string]any{"type": "integer", "minimum": 10, "maximum": 2000},
					"control_pin": map[string]any{"type": "string"},
				},
			},
			Handler: func(args map[string]any, authCtx core.AuthContext) core.ToolResult {
				if !cfg.State().AllowGui {
					return core.ErrorResult(fmt.Errorf("GUI tools are disabled (ALLOW_GUI=0)"))
				}
				if err := auth.VerifyControlPin(authCtx, strArg(args, "control_pin")); err != nil {
					return core.ErrorResult(err)
				}
				keys := strSliceArg(args, "keys")
				if len(keys) == 0 {
					return core.ErrorResult(fmt.Errorf("keys array is required"))
				}
				vks := make([]byte, 0, len(keys))
				for _, k := range keys {
					vk, ok := resolveVK(k)
					if !ok {
						return core.ErrorResult(fmt.Errorf("unsupported key: %s", k))
					}
					vks = append(vks, vk)
				}
				hold := time.Duration(intArg(args, "holdMs", 40)) * time.Millisecond
				for _, vk := range vks {
					_, _, _ = procKeybdEvent.Call(uintptr(vk), 0, 0, 0)
				}
				time.Sleep(hold)
				for i := len(vks) - 1; i >= 0; i-- {
					_, _, _ = procKeybdEvent.Call(uintptr(vks[i]), 0, keyEventKeyUp, 0)
				}
				return core.JSONResult(map[string]any{"ok": true, "keys": keys})
			},
		},
		{
			Name:        "type_text",
			Description: "Paste UTF-8 text into active Windows app.",
			Destructive: true,
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"text"},
				"properties": map[string]any{
					"text":             map[string]any{"type": "string"},
					"restoreClipboard": map[string]any{"type": "boolean"},
					"control_pin":      map[string]any{"type": "string"},
				},
			},
			Handler: func(args map[string]any, authCtx core.AuthContext) core.ToolResult {
				if !cfg.State().AllowGui {
					return core.ErrorResult(fmt.Errorf("GUI tools are disabled (ALLOW_GUI=0)"))
				}
				if err := auth.VerifyControlPin(authCtx, strArg(args, "control_pin")); err != nil {
					return core.ErrorResult(err)
				}
				text := strArg(args, "text")
				// Put UTF-8 text on clipboard via PowerShell and send Ctrl+V
				escaped := strings.ReplaceAll(text, "'", "''")
				choice := core.ResolveShell("pwsh", "powershell")
				exe, argv := core.BuildShellCommand(choice, fmt.Sprintf("Set-Clipboard -Value '%s'", escaped))
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_, stderr, code, _ := runExec(ctx, exe, argv, cfg.State().Cwd)
				if code != 0 {
					return core.ErrorResult(fmt.Errorf("Set-Clipboard failed: %s", stderr))
				}
				_, _, _ = procKeybdEvent.Call(0x11, 0, 0, 0)
				_, _, _ = procKeybdEvent.Call('V', 0, 0, 0)
				time.Sleep(30 * time.Millisecond)
				_, _, _ = procKeybdEvent.Call('V', 0, keyEventKeyUp, 0)
				_, _, _ = procKeybdEvent.Call(0x11, 0, keyEventKeyUp, 0)
				return core.JSONResult(map[string]any{"ok": true, "chars": len([]rune(text))})
			},
		},
	}
}
