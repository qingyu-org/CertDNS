package dns

import (
	"context"
	"testing"
)

func TestRunScheduledSyncSkipsWhileMaintenanceLockHeld(t *testing.T) {
	maintenanceMu.Lock()
	defer maintenanceMu.Unlock()

	s := &DnsService{}
	synced, failed := s.RunScheduledSync(context.Background())
	if synced != 0 || failed != 0 {
		t.Fatalf("expected scheduled sync to be skipped, got synced=%d failed=%d", synced, failed)
	}
	retried, retryFailed := s.RunScheduledRetry(context.Background())
	if retried != 0 || retryFailed != 0 {
		t.Fatalf("expected scheduled retry to be skipped, got synced=%d failed=%d", retried, retryFailed)
	}
}

func TestHuaweiRegionPrefersConfig(t *testing.T) {
	if got := huaweiRegion(map[string]any{"region": "cn-east-3"}); got != "cn-east-3" {
		t.Fatalf("expected config region, got %q", got)
	}
	if got := huaweiRegion(nil); got == "" {
		t.Fatal("expected fallback region")
	}
}
