package dns

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProviderRegistry(t *testing.T) {
	providers := ListProviderCapabilities()
	if len(providers) < 4 {
		t.Fatalf("expected at least 4 providers, got %d", len(providers))
	}
	want := map[string]bool{"aliyun": false, "cloudflare": false, "huaweicloud": false, "tencentcloud": false}
	for _, p := range providers {
		if _, ok := want[p.ProviderKey]; ok {
			want[p.ProviderKey] = true
		}
		if p.ProviderKey == "" || p.AccessProvider == "" || p.DisplayName == "" {
			t.Fatalf("invalid provider definition: %+v", p)
		}
		if len(p.WritableRecordTypes) == 0 {
			t.Fatalf("provider %s has no writable record types", p.ProviderKey)
		}
	}
	for k, ok := range want {
		if !ok {
			t.Fatalf("provider %s not registered", k)
		}
	}
}

func TestProviderTTLDefaults(t *testing.T) {
	wantMin := map[string]int{
		"aliyun":       600,
		"cloudflare":   60,
		"huaweicloud":  1,
		"tencentcloud": 600,
	}
	for key, min := range wantMin {
		caps, ok := GetProviderCapabilities(key)
		if !ok {
			t.Fatalf("provider %s not registered", key)
		}
		if caps.MinTTL != min {
			t.Fatalf("provider %s MinTTL = %d, want %d", key, caps.MinTTL, min)
		}
	}
	if caps, _ := GetProviderCapabilities("cloudflare"); !caps.SupportsAutoTTL || caps.DefaultTTL != 1 {
		t.Fatalf("cloudflare capabilities = %+v, want SupportsAutoTTL=true DefaultTTL=1", caps)
	}
	if caps, _ := GetProviderCapabilities("huaweicloud"); caps.DefaultTTL != 600 || caps.MinTTL != 1 || caps.MaxTTL != 86400 {
		t.Fatalf("huaweicloud capabilities = %+v, want range 1-86400 with default 600", caps)
	}
	if caps, _ := GetProviderCapabilities("tencentcloud"); caps.DefaultTTL != 600 {
		t.Fatalf("tencentcloud DefaultTTL = %d, want 600", caps.DefaultTTL)
	}
}

func TestCloudflareBuildRecordTTLSemantics(t *testing.T) {
	p := &cloudflareProvider{}
	zone := RemoteZoneRef{ExternalID: "zone-1", Name: "example.com"}

	manualTTL := 120
	body := p.buildRecordBody(zone, RecordInput{Name: "www", Type: "A", Value: "1.2.3.4", TTL: &manualTTL, Proxied: boolPtr(false)})
	if body["ttl"] != 120 || body["proxied"] != false {
		t.Fatalf("manual DNS-only body = %+v", body)
	}

	autoTTL := 1
	body = p.buildRecordBody(zone, RecordInput{Name: "www", Type: "A", Value: "1.2.3.4", TTL: &autoTTL, Proxied: boolPtr(false)})
	if body["ttl"] != 1 {
		t.Fatalf("auto TTL body = %+v", body)
	}

	body = p.buildRecordBody(zone, RecordInput{Name: "www", Type: "A", Value: "1.2.3.4", TTL: &manualTTL, Proxied: boolPtr(true)})
	if body["ttl"] != 1 || body["proxied"] != true {
		t.Fatalf("proxied record must force automatic TTL, body = %+v", body)
	}
}

func TestNewProviderCredentialValidation(t *testing.T) {
	if _, err := newCloudflareProvider(map[string]any{}); err == nil {
		t.Fatal("expected cloudflare credential error")
	}
	if _, err := newAliyunProvider(map[string]any{"accessKeyId": "only"}); err == nil {
		t.Fatal("expected aliyun credential error")
	}
	if _, err := newTencentCloudProvider(map[string]any{"secretId": "only"}); err == nil {
		t.Fatal("expected tencent credential error")
	}
	if _, err := newHuaweiCloudProvider(map[string]any{"accessKeyId": "only"}); err == nil {
		t.Fatal("expected huawei credential error")
	}
	if _, err := NewProvider("unknown", nil); err == nil {
		t.Fatal("expected unsupported provider error")
	}
}

func TestCloudflareProviderOperations(t *testing.T) {
	var created, updated, deleted bool
	var lastRecordBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		writeEnv := func(result any) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"errors":  []any{},
				"result":  result,
				"result_info": map[string]any{
					"page": 1, "per_page": 50, "total_count": 1, "total_pages": 1,
				},
			})
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/zones":
			writeEnv([]map[string]any{{"id": "zone-1", "name": "example.com", "name_servers": []string{"NS1.EXAMPLE.COM"}, "created_on": "2024-01-01T00:00:00Z"}})
		case r.Method == http.MethodGet && r.URL.Path == "/zones/zone-1/dns_records":
			writeEnv([]map[string]any{
				{"id": "rec-1", "name": "www.example.com", "type": "A", "content": "1.2.3.4", "ttl": 1, "proxiable": true, "proxied": true},
				{"id": "rec-2", "name": "example.com", "type": "MX", "content": "mail.example.com", "ttl": 300, "priority": 5},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/zones/zone-1/dns_records":
			created = true
			lastRecordBody = map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&lastRecordBody)
			writeEnv(map[string]any{"id": "rec-3", "name": "api.example.com", "type": "A", "content": "5.6.7.8", "ttl": 120})
		case r.Method == http.MethodPut && r.URL.Path == "/zones/zone-1/dns_records/rec-1":
			updated = true
			lastRecordBody = map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&lastRecordBody)
			writeEnv(map[string]any{"id": "rec-1"})
		case r.Method == http.MethodDelete && r.URL.Path == "/zones/zone-1/dns_records/rec-1":
			deleted = true
			writeEnv(map[string]any{"id": "rec-1"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	p, err := newCloudflareProvider(map[string]any{"apiToken": "test-token", "apiBaseUrl": server.URL})
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	ctx := context.Background()
	zones, err := p.ListZones(ctx)
	if err != nil || len(zones) != 1 || zones[0].Name != "example.com" || len(zones[0].Nameservers) != 1 {
		t.Fatalf("list zones = %+v, err=%v", zones, err)
	}
	ref := RemoteZoneRef{ExternalID: "zone-1", Name: "example.com"}
	records, err := p.ListRecords(ctx, ref)
	if err != nil || len(records) != 2 {
		t.Fatalf("list records = %+v, err=%v", records, err)
	}
	if records[0].Name != "www" || records[0].Value != "1.2.3.4" || records[0].Proxied == nil || !*records[0].Proxied {
		t.Fatalf("unexpected first record: %+v", records[0])
	}
	if records[1].Type != "MX" || records[1].Value != "mail.example.com" || records[1].Priority == nil || *records[1].Priority != 5 {
		t.Fatalf("unexpected MX record: %+v", records[1])
	}

	prio := 10
	ttl := 120
	_, err = p.CreateRecord(ctx, ref, RecordInput{Name: "api", Type: "A", Value: "5.6.7.8", TTL: &ttl})
	if err != nil || !created {
		t.Fatalf("create err=%v created=%v", err, created)
	}
	if lastRecordBody["name"] != "api.example.com" || lastRecordBody["ttl"].(float64) != 120 {
		t.Fatalf("unexpected create body: %+v", lastRecordBody)
	}

	cur := records[0]
	if err := p.UpdateRecord(ctx, ref, cur, RecordInput{Name: "www", Type: "A", Value: "9.9.9.9", TTL: &ttl, Proxied: boolPtr(false)}); err != nil || !updated {
		t.Fatalf("update err=%v updated=%v", err, updated)
	}
	if err := p.DeleteRecord(ctx, ref, cur); err != nil || !deleted {
		t.Fatalf("delete err=%v deleted=%v", err, deleted)
	}
	if err := p.SetRecordEnabled(ctx, ref, cur, false); err == nil {
		t.Fatal("expected native toggle to be unsupported on Cloudflare")
	}
	_ = prio
}

func TestCloudflareErrorMapping(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10000,"message":"Authentication error"}]}`))
	}))
	defer server.Close()
	p, err := newCloudflareProvider(map[string]any{"apiToken": "bad", "apiBaseUrl": server.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.ListZones(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	pe, ok := asProviderError(err)
	if !ok || pe.Key != "DNS_PROVIDER_PERMISSION" || pe.HTTPStatus != 422 {
		t.Fatalf("unexpected permission error: %#v", err)
	}
	if strings.Contains(toAPIError(err).Message, "Authentication error") && pe.HTTPStatus != 422 {
		t.Fatal("unexpected mapping")
	}
}

func TestCloudflareListRecordsPaginationCapErrors(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		batch := make([]map[string]any, 0, 100)
		for i := 0; i < 100; i++ {
			batch = append(batch, map[string]any{
				"id": fmt.Sprintf("rec-%d", i), "name": fmt.Sprintf("r%d.example.com", i),
				"type": "A", "content": "1.2.3.4", "ttl": 1,
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"errors":  []any{},
			"result":  batch,
			"result_info": map[string]any{
				"page": 1, "per_page": 100, "total_count": 20100, "total_pages": 201,
			},
		})
	}))
	defer server.Close()
	p, err := newCloudflareProvider(map[string]any{"apiToken": "token", "apiBaseUrl": server.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.ListRecords(context.Background(), RemoteZoneRef{ExternalID: "zone-1", Name: "example.com"})
	if err == nil || !strings.Contains(err.Error(), "分页拉取上限") {
		t.Fatalf("expected pagination cap error, got %v", err)
	}
	if calls != 200 {
		t.Fatalf("expected 200 page requests before failing, got %d", calls)
	}
}

func TestCloudflareListRecordsShortPageStops(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"errors":  []any{},
			"result": []map[string]any{
				{"id": "rec-1", "name": "www.example.com", "type": "A", "content": "1.2.3.4", "ttl": 1},
			},
		})
	}))
	defer server.Close()
	p, err := newCloudflareProvider(map[string]any{"apiToken": "token", "apiBaseUrl": server.URL})
	if err != nil {
		t.Fatal(err)
	}
	records, err := p.ListRecords(context.Background(), RemoteZoneRef{ExternalID: "zone-1", Name: "example.com"})
	if err != nil || len(records) != 1 || calls != 1 {
		t.Fatalf("records=%d calls=%d err=%v", len(records), calls, err)
	}
}
