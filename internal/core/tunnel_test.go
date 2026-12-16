package core

import (
	"strings"
	"testing"
	"time"
)

func TestBuildFRPCConfigUniqueProxyNameAndDomainNormalization(t *testing.T) {
	tomlA, domainA := BuildFRPCConfig("iyuca.cn", 18765, "tok", "mcp.iyuca.cn", 8787)
	tomlB, domainB := BuildFRPCConfig("iyuca.cn", 0, "tok", " https://ZJX.iyuca.cn/mcp ", 8787)

	if domainA != "mcp.iyuca.cn" {
		t.Fatalf("domainA = %q, want mcp.iyuca.cn", domainA)
	}
	if domainB != "zjx.iyuca.cn" {
		t.Fatalf("domainB = %q, want zjx.iyuca.cn", domainB)
	}
	if !strings.Contains(tomlA, `name = "localmcp-mcp-iyuca-cn-8787"`) {
		t.Fatalf("tomlA missing domain-scoped proxy name:\n%s", tomlA)
	}
	if !strings.Contains(tomlB, `name = "localmcp-zjx-iyuca-cn-8787"`) {
		t.Fatalf("tomlB missing domain-scoped proxy name:\n%s", tomlB)
	}
	if !strings.Contains(tomlB, `serverPort = 7000`) {
		t.Fatalf("tomlB should default serverPort to 7000:\n%s", tomlB)
	}
	if !strings.Contains(tomlB, `customDomains = ["zjx.iyuca.cn"]`) {
		t.Fatalf("tomlB customDomains not normalized:\n%s", tomlB)
	}
}

func TestRedactProxyURL(t *testing.T) {
	got := RedactProxyURL("dial via http://alice:s3cr3t@127.0.0.1:7890 and socks5://bob:pw@proxy.local:1080")
	want := "dial via http://***@127.0.0.1:7890 and socks5://***@proxy.local:1080"
	if got != want {
		t.Fatalf("RedactProxyURL = %q, want %q", got, want)
	}
	plain := "http://127.0.0.1:7890"
	if RedactProxyURL(plain) != plain {
		t.Fatalf("expected plain URL unchanged")
	}
}

func TestParseCloudflaredTunnelList(t *testing.T) {
	// Fresh account returns null
	list, err := ParseCloudflaredTunnelList("null\n")
	if err != nil || len(list) != 0 {
		t.Fatalf("expected empty list for null, got len=%d err=%v", len(list), err)
	}
	// Log lines followed by null
	list, err = ParseCloudflaredTunnelList("2026-12-16T00:00:00Z INF Using proxy\nnull\n")
	if err != nil || len(list) != 0 {
		t.Fatalf("expected empty list for prefixed null, got len=%d err=%v", len(list), err)
	}
	// Normal array
	list, err = ParseCloudflaredTunnelList(`[{"id":"t1","name":"demo"}]`)
	if err != nil || len(list) != 1 || list[0].ID != "t1" {
		t.Fatalf("expected 1 entry, got %+v err=%v", list, err)
	}
	// Empty or garbage must fail
	if _, err := ParseCloudflaredTunnelList("   "); err == nil {
		t.Fatalf("expected error on empty stdout")
	}
	if _, err := ParseCloudflaredTunnelList("not-json"); err == nil {
		t.Fatalf("expected error on invalid stdout")
	}
}

func TestIsFakeIPAddressAndPublicIPv4(t *testing.T) {
	for _, fake := range []string{"198.18.0.1", "198.18.255.254", "198.19.12.34"} {
		if !IsFakeIPAddress(fake) {
			t.Fatalf("expected %s to be detected as FakeIP", fake)
		}
		if isPublicIPv4(fake) {
			t.Fatalf("FakeIP %s must not be treated as public IPv4", fake)
		}
	}
	for _, real := range []string{"1.1.1.1", "104.16.132.229", "198.20.0.1", "198.17.255.255"} {
		if IsFakeIPAddress(real) {
			t.Fatalf("expected %s not to be FakeIP", real)
		}
		if !isPublicIPv4(real) {
			t.Fatalf("expected %s to be public IPv4", real)
		}
	}
	for _, nonPub := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "100.64.0.1", "::1"} {
		if isPublicIPv4(nonPub) {
			t.Fatalf("expected %s not to be public IPv4", nonPub)
		}
	}
}

func TestTsfunnelCertReadyAndRetryDelay(t *testing.T) {
	if !isTsfunnelCertReadyEvent(`{"event":"cert_ready","fqdn":"demo.tail123.ts.net"}`) {
		t.Fatalf("expected cert_ready event to match")
	}
	if isTsfunnelCertReadyEvent(`{"event":"ready","url":"https://demo.tail123.ts.net"}`) {
		t.Fatalf("non cert_ready event should not match")
	}
	if d := tunnelRetryDelay(0); d != 5*time.Second {
		t.Fatalf("attempt 0 delay = %v, want 5s", d)
	}
	if d := tunnelRetryDelay(5); d != 60*time.Second {
		t.Fatalf("attempt 5 delay = %v, want 60s", d)
	}
	if d := tunnelRetryDelay(6); d < 3*time.Minute || d >= 3*time.Minute+16*time.Second {
		t.Fatalf("fallback delay = %v, want [3m, 3m16s)", d)
	}

	// Verify Stop cancels scheduled recovery timer cleanly
	cfg := NewRuntimeConfig(t.TempDir())
	tm := NewTunnelManager(cfg)
	tm.mu.Lock()
	tm.mode = "cloudflare_quick"
	tm.status = "error"
	tm.scheduleRecoveryLocked()
	if !tm.autoRecoverable || tm.retryTimer == nil {
		tm.mu.Unlock()
		t.Fatalf("expected autoRecoverable=true and non-nil retryTimer")
	}
	tm.mu.Unlock()

	tm.Stop()
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if tm.autoRecoverable || tm.retryTimer != nil {
		t.Fatalf("expected Stop() to clear recovery state and timer")
	}
}
