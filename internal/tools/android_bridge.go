package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

func androidBridgeURL() string {
	return strings.TrimRight(strings.TrimSpace(os.Getenv("LOCALMCP_ANDROID_BRIDGE")), "/")
}

func callAndroidBridgeJSON(ctx context.Context, path string, payload any) (any, error) {
	base := androidBridgeURL()
	if base == "" {
		return nil, fmt.Errorf("Android bridge is not configured (LOCALMCP_ANDROID_BRIDGE)")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if tok := strings.TrimSpace(os.Getenv("LOCALMCP_ANDROID_BRIDGE_TOKEN")); tok != "" {
		req.Header.Set("X-Bridge-Token", tok)
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("android bridge request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("android bridge HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("android bridge invalid JSON: %w", err)
	}
	return parsed, nil
}

func callAndroidBridgeBytes(ctx context.Context, path string) ([]byte, error) {
	base := androidBridgeURL()
	if base == "" {
		return nil, fmt.Errorf("Android bridge is not configured (LOCALMCP_ANDROID_BRIDGE)")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return nil, err
	}
	if tok := strings.TrimSpace(os.Getenv("LOCALMCP_ANDROID_BRIDGE_TOKEN")); tok != "" {
		req.Header.Set("X-Bridge-Token", tok)
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("android bridge request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("android bridge HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return raw, nil
}
