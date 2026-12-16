package tools

import "testing"

func TestNormalizeInspectMode(t *testing.T) {
	cases := map[string]string{
		"":                  "windows",
		"windows":           "windows",
		"desktop_state":     "windows",
		"get_desktop_state": "windows",
		"list_windows":      "windows",
		"tree":              "tree",
		"window_state":      "tree",
		"get_window_state":  "tree",
		"find":              "find",
	}
	for in, want := range cases {
		if got := normalizeInspectMode(in); got != want {
			t.Fatalf("normalizeInspectMode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDetectWindowProfile(t *testing.T) {
	// Qt app by process name
	p := detectWindowProfile("WeChat.exe", "WeChatMainWndForPC", nil)
	if p == nil || p.Framework != "qt_or_custom" || !p.QtOrCustomScroll || !p.LargeWindow {
		t.Fatalf("expected qt_or_custom + largeWindow for WeChat, got %+v", p)
	}
	// Qt app by UIA tree marker
	p = detectWindowProfile("customapp", "MainWin", []any{
		map[string]any{"className": "qt_scrollarea_viewport", "automationId": "scroll"},
	})
	if p == nil || p.Framework != "qt_or_custom" || !p.QtOrCustomScroll {
		t.Fatalf("expected qt_or_custom via tree marker, got %+v", p)
	}
	// Chromium / Electron large window
	p = detectWindowProfile("Code.exe", "Chrome_WidgetWin_1", nil)
	if p == nil || p.Framework != "chromium_or_electron" || !p.LargeWindow {
		t.Fatalf("expected chromium_or_electron + largeWindow for Code.exe, got %+v", p)
	}
	// Small native app returns nil
	if p := detectWindowProfile("notepad.exe", "Notepad", []any{map[string]any{"className": "Edit"}}); p != nil {
		t.Fatalf("expected nil compat profile for small native window, got %+v", p)
	}
}

func TestClampCuaDelayMs(t *testing.T) {
	if got := clampCuaDelayMs(-10); got != 0 {
		t.Fatalf("negative delay = %d, want 0", got)
	}
	if got := clampCuaDelayMs(250); got != 250 {
		t.Fatalf("normal delay = %d, want 250", got)
	}
	if got := clampCuaDelayMs(99999); got != maxCuaDelayMs {
		t.Fatalf("clamped delay = %d, want %d", got, maxCuaDelayMs)
	}
}
