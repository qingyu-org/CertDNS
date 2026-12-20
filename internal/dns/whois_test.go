package dns

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func clearWhoisCacheForTest() {
	whoisCacheMu.Lock()
	clear(whoisCache)
	whoisCacheMu.Unlock()
}

func TestParseWHOISRegistration(t *testing.T) {
	raw := "Domain Name: example.cn\r\n" +
		"Registrar: Example Registrar\r\n" +
		"Registration Time: 2025-04-26 15:16:23\r\n" +
		"Expiration Time: 2028-04-26 15:16:23\r\n"
	info := parseWHOISRegistration(raw)
	if info == nil || info.Source != "whois" {
		t.Fatalf("unexpected info: %+v", info)
	}
	wantReg := time.Date(2025, 4, 26, 15, 16, 23, 0, time.UTC)
	wantExp := time.Date(2028, 4, 26, 15, 16, 23, 0, time.UTC)
	if info.RegisteredAt == nil || !info.RegisteredAt.Equal(wantReg) {
		t.Fatalf("registeredAt = %v, want %v", info.RegisteredAt, wantReg)
	}
	if info.ExpiresAt == nil || !info.ExpiresAt.Equal(wantExp) {
		t.Fatalf("expiresAt = %v, want %v", info.ExpiresAt, wantExp)
	}

	// Verisign-style fields and Chinese registry labels.
	verisign := "Creation Date: 2020-01-02T03:04:05Z\nRegistry Expiry Date: 2027-01-02T03:04:05Z\n"
	info = parseWHOISRegistration(verisign)
	if info == nil || info.ExpiresAt == nil || info.ExpiresAt.Year() != 2027 {
		t.Fatalf("unexpected verisign info: %+v", info)
	}
	zh := "注册时间: 2021/03/04 05:06:07\n到期时间: 2030.01.02\n"
	info = parseWHOISRegistration(zh)
	if info == nil || info.RegisteredAt == nil || info.RegisteredAt.Year() != 2021 {
		t.Fatalf("unexpected chinese info: %+v", info)
	}
	if info.ExpiresAt == nil || info.ExpiresAt.Year() != 2030 {
		t.Fatalf("unexpected chinese expiry: %+v", info)
	}
	if got := parseWHOISRegistration("Domain Name: example.com\nNo match\n"); got != nil {
		t.Fatalf("expected nil info, got %+v", got)
	}
}

func TestParseWhoisTime(t *testing.T) {
	cases := map[string]time.Time{
		"2028-04-26 15:16:23":             time.Date(2028, 4, 26, 15, 16, 23, 0, time.UTC),
		"2028-04-26 15:16:23 (UTC+8)":     time.Date(2028, 4, 26, 7, 16, 23, 0, time.UTC),
		"2028-04-26 15:16:23 (UTC+08:00)": time.Date(2028, 4, 26, 7, 16, 23, 0, time.UTC),
		"2028-04-26 15:16:23 UTC+8":       time.Date(2028, 4, 26, 7, 16, 23, 0, time.UTC),
		"2028-04-26 15:16:23 +0800":       time.Date(2028, 4, 26, 7, 16, 23, 0, time.UTC),
		"2028-04-26 15:16:23 +08:00":      time.Date(2028, 4, 26, 7, 16, 23, 0, time.UTC),
		"2028-04-26 15:16:23 CST":         time.Date(2028, 4, 26, 7, 16, 23, 0, time.UTC),
		"2028-04-26 15:16:23 (UTC-5)":     time.Date(2028, 4, 26, 20, 16, 23, 0, time.UTC),
		"2028-04-26 15:16:23 (some note)": time.Date(2028, 4, 26, 15, 16, 23, 0, time.UTC),
		"2028.04.26":                      time.Date(2028, 4, 26, 0, 0, 0, 0, time.UTC),
		"26-Apr-2028":                     time.Date(2028, 4, 26, 0, 0, 0, 0, time.UTC),
		"2028/04/26 01:02":                time.Date(2028, 4, 26, 1, 2, 0, 0, time.UTC),
	}
	for input, want := range cases {
		got, ok := parseWhoisTime(input)
		if !ok || !got.Equal(want) {
			t.Fatalf("parseWhoisTime(%q) = %v, %v, want %v", input, got, ok, want)
		}
	}
	if _, ok := parseWhoisTime("not-a-date"); ok {
		t.Fatal("expected invalid date")
	}
	if _, ok := parseWhoisTime("2028-04-26 15:16:23 FOO"); ok {
		t.Fatal("unknown timezone abbreviation must not be treated as UTC")
	}
}

func startFakeWhois(t *testing.T, response string) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				buf := make([]byte, 256)
				_, _ = conn.Read(buf)
				_, _ = io.WriteString(conn, response)
			}(conn)
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return ln
}

func TestFetchWHOISRegistrationUsesResolverAndDialer(t *testing.T) {
	ln := startFakeWhois(t, "Domain Name: example.test\r\nCreation Date: 2024-02-03T04:05:06Z\r\nRegistry Expiry Date: 2029-02-03T04:05:06Z\r\n")
	oldResolve, oldDial := resolveWhoisServer, dialWhois
	clearWhoisCacheForTest()
	resolveWhoisServer = func(ctx context.Context, tld string) (string, error) {
		if tld != "test" {
			t.Fatalf("unexpected tld %q", tld)
		}
		return "whois.test", nil
	}
	dialWhois = func(ctx context.Context, server string) (net.Conn, error) {
		if server != "whois.test" {
			t.Fatalf("unexpected server %q", server)
		}
		return net.Dial("tcp", ln.Addr().String())
	}
	t.Cleanup(func() {
		resolveWhoisServer, dialWhois = oldResolve, oldDial
		clearWhoisCacheForTest()
	})

	info, err := fetchWHOISRegistration(context.Background(), "Example.TEST.")
	if err != nil {
		t.Fatalf("fetch whois: %v", err)
	}
	if info.Source != "whois" || info.ExpiresAt == nil || info.ExpiresAt.Year() != 2029 {
		t.Fatalf("unexpected info: %+v", info)
	}
}

func TestFetchRegistrationFallsBackToWhois(t *testing.T) {
	rdapServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer rdapServer.Close()
	ln := startFakeWhois(t, "Domain Name: example.fallback\r\nRegistration Time: 2025-04-26 15:16:23\r\nExpiration Time: 2028-04-26 15:16:23\r\n")
	oldBase, oldResolve, oldDial := rdapBaseURL, resolveWhoisServer, dialWhois
	rdapBaseURL = rdapServer.URL + "/domain/"
	clearWhoisCacheForTest()
	resolveWhoisServer = func(ctx context.Context, tld string) (string, error) { return "whois.fallback", nil }
	dialWhois = func(ctx context.Context, server string) (net.Conn, error) {
		return net.Dial("tcp", ln.Addr().String())
	}
	t.Cleanup(func() {
		rdapBaseURL, resolveWhoisServer, dialWhois = oldBase, oldResolve, oldDial
		clearWhoisCacheForTest()
	})

	info, err := fetchRegistration(context.Background(), "example.fallback")
	if err != nil {
		t.Fatalf("fetch registration: %v", err)
	}
	if info.Source != "whois" || info.ExpiresAt == nil || info.ExpiresAt.Year() != 2028 {
		t.Fatalf("unexpected info: %+v", info)
	}
}

func TestWhoisQueryForDomain(t *testing.T) {
	if got := whoisQueryForDomain("example.de"); got != "-T dn,ace example.de" {
		t.Fatalf("de query = %q", got)
	}
	if got := whoisQueryForDomain("example.com"); got != "example.com" {
		t.Fatalf("com query = %q", got)
	}
}
