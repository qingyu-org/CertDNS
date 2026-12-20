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

// RDAP endpoint variables so tests can point them at local servers.
var (
	rdapBaseURL            = "https://rdap.org/domain/"
	rdapDigitalPlatBaseURL = "https://rdap.digitalplat.org/domain/"
)

// Private suffixes operated by DigitalPlat FreeDomain expose their delegated
// subdomains through DigitalPlat's own RDAP endpoint.
var digitalPlatRDAPSuffixes = []string{
	"dpdns.org",
	"us.kg",
	"xx.kg",
	"qzz.io",
}

// These shared suffixes do not publish per-subdomain registration data through
// WHOIS/RDAP; show the parent registry domain's registration dates instead.
var parentRegistrationFallbackSuffixes = []string{
	"eu.org",
	"de5.net",
}

type rdapDomain struct {
	LDHName string `json:"ldhName"`
	Events  []struct {
		EventAction string `json:"eventAction"`
		EventDate   string `json:"eventDate"`
	} `json:"events"`
}

func digitalPlatRDAPUserAgent() string {
	// DigitalPlat's edge rejects plain CertDNS/... user agents.
	return "Mozilla/5.0 (compatible; " + app.AppUserAgent + ")"
}

func isDigitalPlatRDAPDomain(zoneName string) bool {
	for _, suffix := range digitalPlatRDAPSuffixes {
		if zoneName == suffix || strings.HasSuffix(zoneName, "."+suffix) {
			return true
		}
	}
	return false
}

func registrationParentFallback(zoneName string) string {
	for _, suffix := range parentRegistrationFallbackSuffixes {
		if zoneName != suffix && strings.HasSuffix(zoneName, "."+suffix) {
			return suffix
		}
	}
	return ""
}

func fetchRDAPRegistrationAt(ctx context.Context, zoneName, endpointBase, userAgent string) (*RegistrationInfo, error) {
	endpoint := endpointBase + url.PathEscape(zoneName)
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/rdap+json, application/json")
	req.Header.Set("User-Agent", userAgent)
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

// fetchRDAPRegistration queries the appropriate RDAP service for the domain,
// preferring dedicated endpoints for private shared suffixes.
func fetchRDAPRegistration(ctx context.Context, zoneName string) (*RegistrationInfo, error) {
	zoneName = NormalizeZoneName(zoneName)
	if zoneName == "" {
		return nil, fmt.Errorf("empty domain")
	}
	if isDigitalPlatRDAPDomain(zoneName) {
		info, err := fetchRDAPRegistrationAt(ctx, zoneName, rdapDigitalPlatBaseURL, digitalPlatRDAPUserAgent())
		if err == nil {
			return info, nil
		}
		generalInfo, generalErr := fetchRDAPRegistrationAt(ctx, zoneName, rdapBaseURL, app.AppUserAgent)
		if generalErr == nil {
			return generalInfo, nil
		}
		return nil, errors.Join(err, generalErr)
	}
	return fetchRDAPRegistrationAt(ctx, zoneName, rdapBaseURL, app.AppUserAgent)
}

// registrationDateScope distinguishes dates that describe the queried domain
// itself from dates inherited from a parent registry domain.
func registrationDateScope(source string) string {
	switch source {
	case "rdap", "whois":
		return "direct"
	case "rdap-parent", "whois-parent":
		return "parent"
	default:
		return ""
	}
}

// canMergeRegistrationDates reports whether missing dates in a lookup response
// may be filled from previously stored data. Manual values and dates from a
// different scope (child domain versus parent domain) must never be reused.
func canMergeRegistrationDates(incoming, existing RegistrationInfo) bool {
	if existing.Source == "manual" {
		return false
	}
	incomingScope := registrationDateScope(incoming.Source)
	existingScope := registrationDateScope(existing.Source)
	switch {
	case incomingScope == "parent":
		return existingScope == "parent"
	case existingScope == "parent":
		return false
	default:
		return true
	}
}

// mergeRegistrationInfo keeps previously known dates when a registry lookup
// only returns a partial response (for example, registration time without an
// expiry date). Fields present in incoming always win.
func mergeRegistrationInfo(incoming, existing RegistrationInfo) RegistrationInfo {
	merged := incoming
	if !canMergeRegistrationDates(incoming, existing) {
		return merged
	}
	if merged.RegisteredAt == nil {
		merged.RegisteredAt = existing.RegisteredAt
	}
	if merged.ExpiresAt == nil {
		merged.ExpiresAt = existing.ExpiresAt
	}
	return merged
}

// fetchRegistrationDirect resolves domain registration dates, preferring RDAP
// and falling back to WHOIS for TLDs or registries without RDAP coverage.
func fetchRegistrationDirect(ctx context.Context, zoneName string) (*RegistrationInfo, error) {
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

func withParentRegistrationSource(source string) string {
	switch source {
	case "rdap":
		return "rdap-parent"
	case "whois":
		return "whois-parent"
	default:
		return source
	}
}

// fetchRegistration resolves domain registration dates, preferring RDAP and
// falling back to WHOIS. Shared suffixes without per-subdomain registry data
// fall back to the parent domain's registration dates.
func fetchRegistration(ctx context.Context, zoneName string) (*RegistrationInfo, error) {
	zoneName = NormalizeZoneName(zoneName)
	if parent := registrationParentFallback(zoneName); parent != "" {
		parentInfo, parentErr := fetchRegistrationDirect(ctx, parent)
		if parentInfo != nil {
			parentInfo.Source = withParentRegistrationSource(parentInfo.Source)
			return parentInfo, nil
		}
		directInfo, directErr := fetchRegistrationDirect(ctx, zoneName)
		if directInfo != nil {
			return directInfo, nil
		}
		return nil, errors.Join(parentErr, directErr)
	}
	return fetchRegistrationDirect(ctx, zoneName)
}
