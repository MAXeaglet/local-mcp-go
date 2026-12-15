package core

import (
	"bufio"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var defaultAndroidFallbackDNS = []string{
	"223.5.5.5:53",
	"119.29.29.29:53",
	"8.8.8.8:53",
	"1.1.1.1:53",
}

// IsAndroidRuntime reports whether the process is running on Android (native APK or Termux).
func IsAndroidRuntime() bool {
	if runtime.GOOS == "android" {
		return true
	}
	return os.Getenv("ANDROID_ROOT") != "" ||
		os.Getenv("TERMUX_VERSION") != "" ||
		os.Getenv("LOCALMCP_ANDROID_BRIDGE") != ""
}

// normalizeDNSAddr normalizes an IP or host:port DNS address to host:port (default port 53).
func normalizeDNSAddr(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(s); err == nil {
		return s
	}
	// Strip IPv6 zone if any or validate plain IP
	if ip := net.ParseIP(s); ip != nil {
		return net.JoinHostPort(ip.String(), "53")
	}
	if strings.Contains(s, ":") {
		// Bare IPv6 with zone (e.g., fe80::1%wlan0)
		return net.JoinHostPort(s, "53")
	}
	return net.JoinHostPort(s, "53")
}

// parseResolvConfNameservers extracts normalized nameserver addresses from a resolv.conf file.
func parseResolvConfNameservers(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var out []string
	seen := make(map[string]struct{})
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "nameserver" {
			addr := normalizeDNSAddr(fields[1])
			if addr != "" {
				if _, ok := seen[addr]; !ok {
					seen[addr] = struct{}{}
					out = append(out, addr)
				}
			}
		}
	}
	return out
}

// resolveAndroidDNSServers collects usable DNS servers for Android/Termux environments
// where /etc/resolv.conf is absent (preventing Go's pure resolver from falling back to [::1]:53).
func resolveAndroidDNSServers() []string {
	var servers []string
	seen := make(map[string]struct{})
	add := func(raw string) {
		addr := normalizeDNSAddr(raw)
		if addr == "" {
			return
		}
		if _, ok := seen[addr]; ok {
			return
		}
		seen[addr] = struct{}{}
		servers = append(servers, addr)
	}

	// 1. Explicit env override (e.g., passed from Android ConnectivityManager.getLinkProperties().dnsServers)
	if envDNS := strings.TrimSpace(os.Getenv("LOCALMCP_DNS_SERVERS")); envDNS != "" {
		for _, part := range strings.FieldsFunc(envDNS, func(r rune) bool {
			return r == ',' || r == ';' || r == ' ' || r == '\t'
		}) {
			add(part)
		}
	}

	// 2. Termux resolv.conf ($PREFIX/etc/resolv.conf and standard Termux prefix)
	if prefix := strings.TrimSpace(os.Getenv("PREFIX")); prefix != "" {
		for _, s := range parseResolvConfNameservers(filepath.Join(prefix, "etc", "resolv.conf")) {
			add(s)
		}
	}
	for _, s := range parseResolvConfNameservers("/data/data/com.termux/files/usr/etc/resolv.conf") {
		add(s)
	}

	// 3. Android system properties (getprop net.dns1..net.dns4)
	if getprop, err := exec.LookPath("getprop"); err == nil {
		for _, prop := range []string{"net.dns1", "net.dns2", "net.dns3", "net.dns4"} {
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			out, err := exec.CommandContext(ctx, getprop, prop).Output()
			cancel()
			if err == nil {
				add(string(out))
			}
		}
	}

	// 4. Public DNS fallback so Go never falls back to broken [::1]:53
	for _, fb := range defaultAndroidFallbackDNS {
		add(fb)
	}
	return servers
}

// ConfigureAndroidDNS configures net.DefaultResolver when running on Android/Termux
// or any Linux environment lacking /etc/resolv.conf (fixes Go pure-resolver [::1]:53 failure).
func ConfigureAndroidDNS() {
	if runtime.GOOS != "android" && runtime.GOOS != "linux" {
		return
	}
	explicit := strings.TrimSpace(os.Getenv("LOCALMCP_DNS_SERVERS")) != ""
	if !explicit && runtime.GOOS != "android" {
		if len(parseResolvConfNameservers("/etc/resolv.conf")) > 0 {
			return
		}
	}

	servers := resolveAndroidDNSServers()
	if len(servers) == 0 {
		return
	}

	dialer := &net.Dialer{Timeout: 3 * time.Second}
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var lastErr error
			for _, srv := range servers {
				conn, err := dialer.DialContext(ctx, network, srv)
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
	}
}
