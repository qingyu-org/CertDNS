package dns

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"qingyu-certdns/internal/app"
)

const (
	ExpiryUnknown  = "unknown"
	ExpiryOK       = "ok"
	ExpiryWithin30 = "within_30d"
	ExpiryWithin7  = "within_7d"
	ExpiryExpired  = "expired"
)

func applyExpiryInfo(z *DnsZone) {
	applyExpiryInfoAt(z, time.Now().UTC())
}

// applyExpiryInfoAt derives ExpiryState and DaysRemaining from registration dates.
func applyExpiryInfoAt(z *DnsZone, now time.Time) {
	if z == nil {
		return
	}
	if z.Registration.ExpiresAt == nil || z.Registration.ExpiresAt.IsZero() {
		z.ExpiryState = ExpiryUnknown
		z.DaysRemaining = nil
		return
	}
	now = now.UTC()
	expires := z.Registration.ExpiresAt.UTC()
	days := int(expires.Sub(now).Hours() / 24)
	if expires.Before(now) && days == 0 {
		days = 0
	}
	z.DaysRemaining = intPtr(days)
	switch {
	case !expires.After(now):
		z.ExpiryState = ExpiryExpired
	case days <= 7:
		z.ExpiryState = ExpiryWithin7
	case days <= 30:
		z.ExpiryState = ExpiryWithin30
	default:
		z.ExpiryState = ExpiryOK
	}
}

// reminderEvent decides whether a reminder should be sent for the zone at now.
// eventType is "expiry" for upcoming expiry thresholds and "expired" once expired.
func reminderEvent(z *DnsZone, globalThresholds []int, now time.Time) (eventType string, thresholdDays int, ok bool) {
	if z == nil || z.Registration.ExpiresAt == nil {
		return "", 0, false
	}
	now = now.UTC()
	expires := z.Registration.ExpiresAt.UTC()
	if !expires.After(now) {
		return "expired", 0, true
	}
	thresholds := z.ReminderThresholds(globalThresholds)
	if len(thresholds) == 0 {
		return "", 0, false
	}
	days := int(expires.Sub(now).Hours() / 24)
	asc := append([]int(nil), thresholds...)
	sort.Ints(asc)
	for _, t := range asc {
		if t < 0 {
			continue
		}
		if days <= t {
			return "expiry", t, true
		}
	}
	return "", 0, false
}

// ReminderThresholds returns the effective thresholds for the zone.
// Zone-level positive ReminderDays overrides the global list.
func (z *DnsZone) ReminderThresholds(global []int) []int {
	if z != nil && z.ReminderDays > 0 {
		return []int{z.ReminderDays}
	}
	if len(global) == 0 {
		return []int{30, 14, 7, 3, 1, 0}
	}
	out := make([]int, 0, len(global))
	for _, t := range global {
		if t >= 0 && t <= 3650 {
			out = append(out, t)
		}
	}
	return out
}

// --- RDAP ---

// rdapBaseURL is a variable so tests can point at a local server.
var rdapBaseURL = "https://rdap.org/domain/"

type rdapDomain struct {
	LDHName string `json:"ldhName"`
	Events  []struct {
		EventAction string `json:"eventAction"`
		EventDate   string `json:"eventDate"`
	} `json:"events"`
}

// fetchRDAPRegistration queries the public RDAP bootstrap service for domain registration dates.
func fetchRDAPRegistration(ctx context.Context, zoneName string) (*RegistrationInfo, error) {
	zoneName = NormalizeZoneName(zoneName)
	if zoneName == "" {
		return nil, fmt.Errorf("empty domain")
	}
	endpoint := rdapBaseURL + url.PathEscape(zoneName)
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/rdap+json, application/json")
	req.Header.Set("User-Agent", app.AppUserAgent)
	resp, err := (&http.Client{Timeout: 7 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("rdap status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var data rdapDomain
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	info := &RegistrationInfo{
		Source:    "rdap",
		CheckedAt: &now,
	}
	for _, ev := range data.Events {
		t, ok := parseTimeFlexible(strings.TrimSpace(ev.EventDate))
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(ev.EventAction)) {
		case "registration":
			if info.RegisteredAt == nil {
				ts := t
				info.RegisteredAt = &ts
			}
		case "expiration":
			if info.ExpiresAt == nil {
				ts := t
				info.ExpiresAt = &ts
			}
		}
	}
	if info.ExpiresAt == nil && info.RegisteredAt == nil {
		return nil, fmt.Errorf("no registration events in rdap response")
	}
	return info, nil
}

// mergeRegistrationInfo keeps previously known dates when a registry lookup
// only returns a partial response (for example, registration time without an
// expiry date). Fields present in incoming always win.
func mergeRegistrationInfo(incoming, existing RegistrationInfo) RegistrationInfo {
	merged := incoming
	if merged.RegisteredAt == nil {
		merged.RegisteredAt = existing.RegisteredAt
	}
	if merged.ExpiresAt == nil {
		merged.ExpiresAt = existing.ExpiresAt
	}
	return merged
}

// fetchRegistration resolves domain registration dates, preferring RDAP and
// falling back to WHOIS for TLDs or registries without RDAP coverage.
func fetchRegistration(ctx context.Context, zoneName string) (*RegistrationInfo, error) {
	rdapInfo, rdapErr := fetchRDAPRegistration(ctx, zoneName)
	if rdapInfo != nil && rdapInfo.ExpiresAt != nil {
		return rdapInfo, nil
	}
	whoisInfo, whoisErr := fetchWHOISRegistration(ctx, zoneName)
	if whoisInfo != nil {
		if rdapInfo != nil {
			if whoisInfo.RegisteredAt == nil {
				whoisInfo.RegisteredAt = rdapInfo.RegisteredAt
			}
			if whoisInfo.ExpiresAt == nil {
				whoisInfo.ExpiresAt = rdapInfo.ExpiresAt
			}
		}
		return whoisInfo, nil
	}
	if rdapInfo != nil {
		return rdapInfo, nil
	}
	if rdapErr != nil && whoisErr != nil {
		return nil, errors.Join(rdapErr, whoisErr)
	}
	if rdapErr != nil {
		return nil, rdapErr
	}
	return nil, whoisErr
}
