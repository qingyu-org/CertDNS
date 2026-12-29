package dns

import (
	"context"
	"testing"
	"time"

	"qingyu-certdns/internal/domain"
)

type retryStubProvider struct {
	Provider
	listRecords func(ctx context.Context, zone RemoteZoneRef) ([]RemoteRecord, error)
}

func (p *retryStubProvider) ListRecords(ctx context.Context, zone RemoteZoneRef) ([]RemoteRecord, error) {
	return p.listRecords(ctx, zone)
}

func TestListZoneRecordsWithRetryRetriesTransientErrors(t *testing.T) {
	access := &domain.Access{Meta: domain.Meta{Id: "acc1"}, Provider: "cloudflare", Config: map[string]any{}}
	providerCalls := 0
	delays := []time.Duration{}
	s := &DnsService{
		retryAttempts:  3,
		retryBaseDelay: 700 * time.Millisecond,
		retrySleep: func(_ context.Context, delay time.Duration) error {
			delays = append(delays, delay)
			return nil
		},
	}
	s.newProvider = func(_ string, _ map[string]any) (Provider, error) {
		providerCalls++
		attempt := providerCalls
		return &retryStubProvider{listRecords: func(_ context.Context, _ RemoteZoneRef) ([]RemoteRecord, error) {
			if attempt < 3 {
				return nil, &ProviderError{Key: "DNS_PROVIDER_TIMEOUT", Message: "Cloudflare 响应超时", HTTPStatus: 504, Retryable: true}
			}
			return []RemoteRecord{{ExternalID: "rec-1", Name: "www", Type: "A", Value: "1.2.3.4", TTL: 600, Enabled: true}}, nil
		}}, nil
	}

	remotes, caps, err := s.listZoneRecordsWithRetry(context.Background(), access, &DnsZone{ExternalID: "zone-1", Name: "example.com"})
	if err != nil {
		t.Fatalf("listZoneRecordsWithRetry error: %v", err)
	}
	if providerCalls != 3 {
		t.Fatalf("provider calls = %d, want 3 (each retry recreates the provider client)", providerCalls)
	}
	if len(remotes) != 1 || remotes[0].Value != "1.2.3.4" {
		t.Fatalf("unexpected records: %+v", remotes)
	}
	if caps.ProviderKey != "cloudflare" {
		t.Fatalf("unexpected capabilities: %+v", caps)
	}
	if len(delays) != 2 || delays[0] != 700*time.Millisecond || delays[1] != 1400*time.Millisecond {
		t.Fatalf("unexpected retry delays: %v", delays)
	}
}

func TestListZoneRecordsWithRetrySkipsNonRetryableErrors(t *testing.T) {
	access := &domain.Access{Meta: domain.Meta{Id: "acc1"}, Provider: "cloudflare", Config: map[string]any{}}
	providerCalls := 0
	s := &DnsService{
		retryAttempts:  3,
		retryBaseDelay: 10 * time.Millisecond,
		retrySleep: func(context.Context, time.Duration) error {
			t.Fatal("retry sleep should not be called for non-retryable errors")
			return nil
		},
	}
	s.newProvider = func(_ string, _ map[string]any) (Provider, error) {
		providerCalls++
		return &retryStubProvider{listRecords: func(_ context.Context, _ RemoteZoneRef) ([]RemoteRecord, error) {
			return nil, &ProviderError{Key: "DNS_PROVIDER_PERMISSION", HTTPStatus: 422}
		}}, nil
	}

	_, _, err := s.listZoneRecordsWithRetry(context.Background(), access, &DnsZone{ExternalID: "zone-1", Name: "example.com"})
	if err == nil {
		t.Fatal("expected error")
	}
	if providerCalls != 1 {
		t.Fatalf("provider calls = %d, want 1", providerCalls)
	}
}

func TestListZoneRecordsWithRetryStopsWhenContextCanceled(t *testing.T) {
	access := &domain.Access{Meta: domain.Meta{Id: "acc1"}, Provider: "cloudflare", Config: map[string]any{}}
	providerCalls := 0
	s := &DnsService{
		retryAttempts:  3,
		retryBaseDelay: 10 * time.Millisecond,
		retrySleep: func(context.Context, time.Duration) error {
			t.Fatal("retry sleep should not be called with canceled context")
			return nil
		},
	}
	s.newProvider = func(_ string, _ map[string]any) (Provider, error) {
		providerCalls++
		return &retryStubProvider{listRecords: func(_ context.Context, _ RemoteZoneRef) ([]RemoteRecord, error) {
			return nil, &ProviderError{Key: "DNS_PROVIDER_TIMEOUT", Retryable: true}
		}}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, _ = s.listZoneRecordsWithRetry(ctx, access, &DnsZone{ExternalID: "zone-1", Name: "example.com"})
	if providerCalls != 1 {
		t.Fatalf("provider calls = %d, want 1", providerCalls)
	}
}

func TestSyncFailureState(t *testing.T) {
	if got := syncFailureState(&ProviderError{Key: "DNS_PROVIDER_TIMEOUT", Retryable: true}); got != "sync_warning" {
		t.Fatalf("timeout failure state = %q, want sync_warning", got)
	}
	if got := syncFailureState(&ProviderError{Key: "DNS_PROVIDER_PERMISSION", Retryable: false}); got != "sync_error" {
		t.Fatalf("permission failure state = %q, want sync_error", got)
	}
	if got := effectiveZoneSyncState("sync_error", "DNS_PROVIDER_TIMEOUT"); got != "sync_warning" {
		t.Fatalf("legacy timeout state = %q, want sync_warning", got)
	}
	if got := effectiveZoneSyncState("sync_error", "DNS_PROVIDER_PERMISSION"); got != "sync_error" {
		t.Fatalf("permission state = %q, want sync_error", got)
	}
	if got := effectiveZoneSyncState("sync_error", "DNS_PROVIDER_UNAVAILABLE"); got != "sync_error" {
		t.Fatalf("ambiguous legacy unavailable state = %q, want sync_error", got)
	}
}

func TestShouldAutoRetryZone(t *testing.T) {
	cases := []struct {
		name string
		zone *DnsZone
		want bool
	}{
		{"nil", nil, false},
		{"active", &DnsZone{State: "active"}, false},
		{"warning", &DnsZone{State: "sync_warning", LastErrorKey: "DNS_PROVIDER_TIMEOUT"}, true},
		{"legacy timeout error", &DnsZone{State: "sync_error", LastErrorKey: "DNS_PROVIDER_TIMEOUT"}, true},
		{"legacy ambiguous unavailable error", &DnsZone{State: "sync_error", LastErrorKey: "DNS_PROVIDER_UNAVAILABLE"}, false},
		{"permission error", &DnsZone{State: "sync_error", LastErrorKey: "DNS_PROVIDER_PERMISSION"}, false},
	}
	for _, tc := range cases {
		if got := shouldAutoRetryZone(tc.zone); got != tc.want {
			t.Errorf("%s: shouldAutoRetryZone = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestRetryDelayCaps(t *testing.T) {
	if got := retryDelay(1, 700*time.Millisecond); got != 700*time.Millisecond {
		t.Fatalf("attempt 1 delay = %v", got)
	}
	if got := retryDelay(2, 700*time.Millisecond); got != 1400*time.Millisecond {
		t.Fatalf("attempt 2 delay = %v", got)
	}
	if got := retryDelay(10, 700*time.Millisecond); got != maxSyncRetryDelay {
		t.Fatalf("attempt 10 delay = %v, want %v", got, maxSyncRetryDelay)
	}
}
