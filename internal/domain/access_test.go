package domain

import (
	"encoding/json"
	"testing"

	xmaps "qingyu-certdns/pkg/utils/maps"
)

func TestAccessConfigForSSHPopulate(t *testing.T) {
	raw := map[string]any{
		"host":               "127.0.0.1",
		"port":               float64(2222),
		"authMethod":         "password",
		"username":           "root",
		"password":           "secret",
		"hostKeyCheckPolicy": "strict",
		"hostKey":            "ssh-ed25519 AAAA",
		"jumpServers": []any{
			map[string]any{
				"host":       "10.0.0.1",
				"port":       float64(2200),
				"authMethod": "key",
				"username":   "jump",
				"key":        "PRIVATE KEY",
			},
		},
	}

	var got AccessConfigForSSH
	if err := xmaps.Populate(raw, &got); err != nil {
		t.Fatalf("Populate() error = %v", err)
	}

	if got.Host != "127.0.0.1" || got.Port != 2222 {
		t.Fatalf("server host/port = %q/%d, want 127.0.0.1/2222", got.Host, got.Port)
	}
	if got.AuthMethod != "password" || got.Username != "root" || got.Password != "secret" {
		t.Fatalf("server credentials were not populated: %+v", got.AccessConfigForSSHServerConfig)
	}
	if got.HostKeyCheckPolicy != "strict" || got.HostKey != "ssh-ed25519 AAAA" {
		t.Fatalf("server host key settings were not populated: %+v", got.AccessConfigForSSHServerConfig)
	}
	if len(got.JumpServers) != 1 {
		t.Fatalf("jump servers = %d, want 1", len(got.JumpServers))
	}
	if got.JumpServers[0].Host != "10.0.0.1" || got.JumpServers[0].Port != 2200 || got.JumpServers[0].Key != "PRIVATE KEY" {
		t.Fatalf("jump server was not populated: %+v", got.JumpServers[0])
	}

	data, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var flat map[string]any
	if err := json.Unmarshal(data, &flat); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if flat["host"] != "127.0.0.1" || flat["port"] != float64(2222) {
		t.Fatalf("SSH server fields should stay flat in JSON: %s", data)
	}
	if _, nested := flat["AccessConfigForSSHServerConfig"]; nested {
		t.Fatalf("SSH server fields should not be nested in JSON: %s", data)
	}
}

func TestAccessConfigForACMECAPopulateEmbeddedEAB(t *testing.T) {
	raw := map[string]any{
		"eabKid":     "kid-1",
		"eabHmacKey": "hmac-1",
		"endpoint":   "https://example.com/acme",
	}

	var got AccessConfigForACMECA
	if err := xmaps.Populate(raw, &got); err != nil {
		t.Fatalf("Populate() error = %v", err)
	}
	if got.EabKid != "kid-1" || got.EabHmacKey != "hmac-1" || got.Endpoint != "https://example.com/acme" {
		t.Fatalf("unexpected config: %+v", got)
	}
}
