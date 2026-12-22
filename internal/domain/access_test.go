package domain_test

import (
	"encoding/json"
	"testing"

	"qingyu-certdns/internal/domain"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func TestPopulateSSHAccessConfig(t *testing.T) {
	config := map[string]any{
		"host":               "192.0.2.1",
		"port":               float64(2222),
		"authMethod":         "key",
		"username":           "deploy",
		"key":                "target-key",
		"hostKeyCheckPolicy": "strict",
		"hostKey":            "target-host-key",
		"jumpServers": []any{
			map[string]any{"host": "192.0.2.2", "port": "2200", "username": "jump"},
		},
	}

	var got domain.AccessConfigForSSH
	if err := xmaps.Populate(config, &got); err != nil {
		t.Fatal(err)
	}

	want := domain.AccessConfigForSSHServerConfig{
		Host:               "192.0.2.1",
		Port:               2222,
		AuthMethod:         "key",
		Username:           "deploy",
		Key:                "target-key",
		HostKeyCheckPolicy: "strict",
		HostKey:            "target-host-key",
	}
	if got.AccessConfigForSSHServerConfig != want {
		t.Errorf("target = %+v, want %+v", got.AccessConfigForSSHServerConfig, want)
	}
	jump := domain.AccessConfigForSSHServerConfig{Host: "192.0.2.2", Port: 2200, Username: "jump"}
	if len(got.JumpServers) != 1 || got.JumpServers[0] != jump {
		t.Errorf("jumpServers = %+v, want [%+v]", got.JumpServers, jump)
	}
}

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

	var got domain.AccessConfigForSSH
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

	var got domain.AccessConfigForACMECA
	if err := xmaps.Populate(raw, &got); err != nil {
		t.Fatalf("Populate() error = %v", err)
	}
	if got.EabKid != "kid-1" || got.EabHmacKey != "hmac-1" || got.Endpoint != "https://example.com/acme" {
		t.Fatalf("unexpected config: %+v", got)
	}
}
