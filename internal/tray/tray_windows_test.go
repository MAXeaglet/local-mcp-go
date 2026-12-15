//go:build windows

package tray

import (
	"testing"
	"unsafe"
)

func TestNotifyIconDataWSize(t *testing.T) {
	got := unsafe.Sizeof(notifyIconDataW{})
	want := uintptr(952) // NOTIFYICONDATAW_V2_SIZE on 64-bit Windows
	if unsafe.Sizeof(uintptr(0)) == 4 {
		want = 936 // NOTIFYICONDATAW_V2_SIZE on 32-bit Windows
	}
	if got != want {
		t.Fatalf("notifyIconDataW size = %d, want %d (Shell_NotifyIconW rejects invalid cbSize)", got, want)
	}
}
