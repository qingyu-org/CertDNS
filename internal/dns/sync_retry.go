package dns

import (
	"context"
	"errors"
	"time"

	"qingyu-certdns/internal/app"
	"qingyu-certdns/internal/domain"
)

const (
	defaultSyncRetryAttempts  = 3
	defaultSyncRetryBaseDelay = 700 * time.Millisecond
	maxSyncRetryDelay         = 4 * time.Second
)

func (s *DnsService) syncRetryAttempts() int {
	if s.retryAttempts > 0 {
		return s.retryAttempts
	}
	return defaultSyncRetryAttempts
}

func (s *DnsService) syncRetryBaseDelay() time.Duration {
	if s.retryBaseDelay > 0 {
		return s.retryBaseDelay
	}
	return defaultSyncRetryBaseDelay
}

func (s *DnsService) sleepSyncRetry(ctx context.Context, delay time.Duration) error {
	if s.retrySleep != nil {
		return s.retrySleep(ctx, delay)
	}
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func retryDelay(attempt int, base time.Duration) time.Duration {
	if base <= 0 || attempt <= 0 {
		return 0
	}
	delay := base
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= maxSyncRetryDelay {
			return maxSyncRetryDelay
		}
	}
	if delay > maxSyncRetryDelay {
		return maxSyncRetryDelay
	}
	return delay
}

func isRetryableProviderError(err error) bool {
	if err == nil {
		return false
	}
	pe, ok := asProviderError(err)
	return ok && pe.Retryable
}

// isTransientSyncError reports whether a sync failure was caused by a
// temporary provider/network issue that should be shown as a warning and
// retried automatically instead of being treated as a hard sync error.
func isTransientSyncError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	return isRetryableProviderError(err)
}

func syncFailureState(err error) string {
	if isTransientSyncError(err) {
		return "sync_warning"
	}
	return "sync_error"
}

// isLegacyTransientSyncErrorKey maps old persisted error keys that are
// unambiguous transient failures. DNS_PROVIDER_UNAVAILABLE is intentionally
// excluded because it also covers non-retryable errors such as incomplete
// pagination; new failures store their transient state explicitly.
func isLegacyTransientSyncErrorKey(key string) bool {
	switch key {
	case "DNS_PROVIDER_TIMEOUT", "DNS_RATE_LIMITED":
		return true
	default:
		return false
	}
}

func effectiveZoneSyncState(state, errKey string) string {
	if state == "sync_error" && isLegacyTransientSyncErrorKey(errKey) {
		return "sync_warning"
	}
	return state
}

func shouldAutoRetryZone(zone *DnsZone) bool {
	if zone == nil {
		return false
	}
	state := effectiveZoneSyncState(zone.State, zone.LastErrorKey)
	return state == "sync_warning"
}

// listZoneRecordsWithRetry refreshes a zone snapshot with automatic retries.
// Every attempt builds a fresh provider client so retries establish a new
// connection and re-resolve the provider API hostname instead of reusing a
// stale transport. Only idempotent read calls are retried.
func (s *DnsService) listZoneRecordsWithRetry(ctx context.Context, access *domain.Access, zone *DnsZone) ([]RemoteRecord, ProviderCapabilities, error) {
	ref := RemoteZoneRef{ExternalID: zone.ExternalID, Name: zone.Name}
	attempts := s.syncRetryAttempts()
	baseDelay := s.syncRetryBaseDelay()
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		provider, caps, err := s.providerFor(access)
		if err != nil {
			return nil, ProviderCapabilities{}, err
		}
		remotes, err := provider.ListRecords(ctx, ref)
		if err == nil {
			return remotes, caps, nil
		}
		lastErr = err
		if attempt >= attempts || ctx.Err() != nil || !isRetryableProviderError(err) {
			break
		}
		delay := retryDelay(attempt, baseDelay)
		if pb := app.GetApp(); pb.IsBootstrapped() {
			pb.Logger().Warn("dns zone sync failed, retrying",
				"zone", zone.Name,
				"attempt", attempt,
				"maxAttempts", attempts,
				"errorKey", toAPIError(err).Key,
				"delay", delay.String(),
			)
		}
		if sleepErr := s.sleepSyncRetry(ctx, delay); sleepErr != nil {
			break
		}
	}
	return nil, ProviderCapabilities{}, lastErr
}
