package dns

import (
	"strings"
	"testing"
)

func TestNormalizeRecordName(t *testing.T) {
	cases := []struct {
		zone, in, want string
		wantErr        bool
	}{
		{"example.com", "", "@", false},
		{"example.com", "@", "@", false},
		{"example.com", "www", "www", false},
		{"example.com", "WWW.Example.COM.", "www", false},
		{"example.com", "www.example.com", "www", false},
		{"example.com", "*.api", "*.api", false},
		{"example.com", "a.b", "a.b", false},
		{"example.com", "example.com", "@", false},
		{"example.com", "bad name", "", true},
		{"example.com", "a..b", "", true},
		{"example.com", "a.*", "", true},
		{"example.com", ".leading", "", true},
	}
	for _, tc := range cases {
		got, err := NormalizeRecordName(tc.zone, tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("NormalizeRecordName(%q,%q) expected error, got %q", tc.zone, tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizeRecordName(%q,%q) unexpected error: %v", tc.zone, tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("NormalizeRecordName(%q,%q) = %q, want %q", tc.zone, tc.in, got, tc.want)
		}
	}
}

func TestRecordFQDNAndRelative(t *testing.T) {
	if got := RecordFQDN("example.com", "@"); got != "example.com" {
		t.Fatalf("apex FQDN = %q", got)
	}
	if got := RecordFQDN("example.com", "www"); got != "www.example.com" {
		t.Fatalf("sub FQDN = %q", got)
	}
	if got := RelativeRecordName("example.com", "www.example.com."); got != "www" {
		t.Fatalf("relative = %q", got)
	}
	if got := RelativeRecordName("example.com", "example.com"); got != "@" {
		t.Fatalf("apex relative = %q", got)
	}
}

func TestNormalizeRecordInput(t *testing.T) {
	caps, ok := GetProviderCapabilities("cloudflare")
	if !ok {
		t.Fatal("cloudflare provider not registered")
	}
	ttl := 1
	in := RecordInput{Name: "WWW.example.com", Type: "a", Value: " 1.2.3.4 ", TTL: &ttl, Proxied: boolPtr(true), Remark: " web "}
	out, err := NormalizeRecordInput("example.com", caps, in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Name != "www" || out.Type != "A" || out.Value != "1.2.3.4" || out.TTL == nil || *out.TTL != 1 {
		t.Fatalf("unexpected normalized input: %+v", out)
	}
	if out.Proxied == nil || !*out.Proxied {
		t.Fatalf("expected proxied true")
	}
	if out.LineID != "default" {
		t.Fatalf("line = %q", out.LineID)
	}

	// TTL range
	badTTL := 30
	if _, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "www", Type: "A", Value: "1.2.3.4", TTL: &badTTL}); err == nil {
		t.Fatal("expected TTL validation error")
	}
	// Cloudflare manual TTL minimum is 60 seconds; TTL=1 is the automatic marker.
	minManual := 60
	out, err = NormalizeRecordInput("example.com", caps, RecordInput{Name: "www", Type: "A", Value: "1.2.3.4", TTL: &minManual, Proxied: boolPtr(false)})
	if err != nil || out.TTL == nil || *out.TTL != 60 {
		t.Fatalf("expected 60s manual TTL to be accepted, out=%+v err=%v", out, err)
	}
	autoTTL := 1
	out, err = NormalizeRecordInput("example.com", caps, RecordInput{Name: "www", Type: "A", Value: "1.2.3.4", TTL: &autoTTL})
	if err != nil || out.TTL == nil || *out.TTL != 1 {
		t.Fatalf("expected TTL=1 auto marker to be accepted, out=%+v err=%v", out, err)
	}
	// Invalid IPv4
	if _, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "www", Type: "A", Value: "999.1.1.1"}); err == nil {
		t.Fatal("expected A validation error")
	}
	// Apex CNAME
	if _, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "@", Type: "CNAME", Value: "target.example.net"}); err == nil {
		t.Fatal("expected apex CNAME rejection")
	}
	// SRV
	port := 443
	prio := 10
	weight := 5
	srv, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "_https._tcp", Type: "SRV", Value: "server.example.com", Priority: &prio, Weight: &weight, Port: &port})
	if err != nil {
		t.Fatalf("SRV unexpected error: %v", err)
	}
	if srv.Value != "server.example.com" || srv.Port == nil || *srv.Port != 443 {
		t.Fatalf("unexpected SRV normalization: %+v", srv)
	}
	if _, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "badname", Type: "SRV", Value: "server.example.com", Port: &port}); err == nil {
		t.Fatal("expected SRV name validation error")
	}
	// MX default priority
	mx, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "@", Type: "MX", Value: "mail.example.com."})
	if err != nil {
		t.Fatalf("MX unexpected error: %v", err)
	}
	if mx.Priority == nil || *mx.Priority != 10 || mx.Value != "mail.example.com" {
		t.Fatalf("unexpected MX normalization: %+v", mx)
	}
	// CAA
	caa, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "@", Type: "CAA", Value: `0 ISSUE "letsencrypt.org"`})
	if err != nil {
		t.Fatalf("CAA unexpected error: %v", err)
	}
	if caa.Value != `0 issue "letsencrypt.org"` {
		t.Fatalf("unexpected CAA value: %q", caa.Value)
	}
	if _, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "@", Type: "CAA", Value: "0 issue letsencrypt.org"}); err == nil {
		t.Fatal("expected CAA validation error")
	}
	// TXT control characters
	if _, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "txt", Type: "TXT", Value: "line1\nline2"}); err == nil {
		t.Fatal("expected TXT control char rejection")
	}
	// Proxied on unsupported type
	if _, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "txt", Type: "TXT", Value: "ok", Proxied: boolPtr(true)}); err == nil {
		t.Fatal("expected proxied capability rejection")
	}
	// TXT preserves leading and trailing spaces
	txt, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "txt", Type: "TXT", Value: "  spaced value  "})
	if err != nil {
		t.Fatalf("TXT unexpected error: %v", err)
	}
	if txt.Value != "  spaced value  " {
		t.Fatalf("TXT value should keep surrounding spaces, got %q", txt.Value)
	}
	// Empty TXT
	if _, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "txt", Type: "TXT", Value: "  "}); err == nil {
		t.Fatal("expected TXT empty rejection")
	}
}

func TestNormalizeRecordInputAliyunTTL(t *testing.T) {
	caps, ok := GetProviderCapabilities("aliyun")
	if !ok {
		t.Fatal("aliyun provider not registered")
	}
	ttl := 600
	out, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "www", Type: "A", Value: "1.2.3.4", TTL: &ttl})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.TTL == nil || *out.TTL != 600 {
		t.Fatalf("ttl = %v", out.TTL)
	}
	if out.LineID != "default" {
		t.Fatalf("line = %q", out.LineID)
	}
	if _, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "www", Type: "A", Value: "1.2.3.4", Remark: "x"}); err == nil {
		t.Fatal("expected remark capability rejection")
	}
	bad := 100
	if _, err := NormalizeRecordInput("example.com", caps, RecordInput{Name: "www", Type: "A", Value: "1.2.3.4", TTL: &bad}); err == nil {
		t.Fatal("expected min TTL rejection")
	}
}

func TestRecordFingerprint(t *testing.T) {
	p := 10
	r1 := RemoteRecord{Name: "www", Type: "MX", Value: "mail.example.com", TTL: 600, Priority: &p, LineID: "default", Enabled: true}
	r2 := r1
	r2.ExternalID = "different-id"
	r2.Remark = "ignored? no"
	if RecordFingerprint(r1) == RecordFingerprint(r2) {
		t.Fatal("fingerprint should include remark")
	}
	r3 := r1
	if RecordFingerprint(r1) != RecordFingerprint(r3) {
		t.Fatal("fingerprint must be deterministic")
	}
	r4 := r1
	r4.TTL = 300
	if RecordFingerprint(r1) == RecordFingerprint(r4) {
		t.Fatal("fingerprint should change with TTL")
	}
}

func TestTruncateValue(t *testing.T) {
	v := TruncateValue(strings.Repeat("a", 200), 50)
	if !strings.HasSuffix(v, "…") || len([]rune(v)) != 51 {
		t.Fatalf("unexpected truncation: %q", v)
	}
	if TruncateValue("a\nb", 120) != "a b" {
		t.Fatal("newlines should be flattened")
	}
}
