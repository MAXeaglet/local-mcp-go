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
