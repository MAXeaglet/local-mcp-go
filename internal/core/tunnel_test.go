package core

import (
	"strings"
	"testing"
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
