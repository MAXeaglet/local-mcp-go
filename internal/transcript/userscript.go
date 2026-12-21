package transcript

import (
	_ "embed"
	"strings"
)

//go:embed gemini_web_collector.user.js
var geminiWebCollectorTemplate string

// RenderGeminiUserscript returns the Tampermonkey userscript optionally pre-configured
// with the local endpoint URL and dedicated write-only ingest token.
func RenderGeminiUserscript(endpoint, ingestToken string) string {
	out := geminiWebCollectorTemplate
	if ep := strings.TrimRight(strings.TrimSpace(endpoint), "/"); ep != "" {
		out = strings.ReplaceAll(out, "__LOCALMCP_ENDPOINT__", ep)
	}
	if tok := strings.TrimSpace(ingestToken); tok != "" {
		out = strings.ReplaceAll(out, "__LOCALMCP_INGEST_TOKEN__", tok)
	}
	return out
}
