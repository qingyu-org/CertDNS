package dns

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestApplyExpiryInfoAt(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		expires   *time.Time
		wantState string
		wantDays  *int
	}{
		{"unknown", nil, ExpiryUnknown, nil},
		{"far", timePtr(now.Add(60 * 24 * time.Hour)), ExpiryOK, intPtr(60)},
		{"within30", timePtr(now.Add(20 * 24 * time.Hour)), ExpiryWithin30, intPtr(20)},
		{"within7", timePtr(now.Add(3 * 24 * time.Hour)), ExpiryWithin7, intPtr(3)},
		{"expired", timePtr(now.Add(-2 * 24 * time.Hour)), ExpiryExpired, intPtr(-2)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			z := &DnsZone{Registration: RegistrationInfo{ExpiresAt: tc.expires}}
			applyExpiryInfoAt(z, now)
			if z.ExpiryState != tc.wantState {
				t.Fatalf("state = %q, want %q", z.ExpiryState, tc.wantState)
			}
			if tc.wantDays == nil {
				if z.DaysRemaining != nil {
					t.Fatalf("days = %v, want nil", *z.DaysRemaining)
				}
			} else if z.DaysRemaining == nil || *z.DaysRemaining != *tc.wantDays {
				t.Fatalf("days = %v, want %d", z.DaysRemaining, *tc.wantDays)
			}
		})
	}
}

func timePtr(t time.Time) *time.Time { return &t }

func TestReminderEvent(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	thresholds := []int{30, 14, 7, 3, 1, 0}
	z := &DnsZone{Registration: RegistrationInfo{ExpiresAt: timePtr(now.Add(20 * 24 * time.Hour))}}
	event, threshold, ok := reminderEvent(z, thresholds, now)
	if !ok || event != "expiry" || threshold != 30 {
		t.Fatalf("got event=%q threshold=%d ok=%v, want expiry/30/true", event, threshold, ok)
	}
	z.Registration.ExpiresAt = timePtr(now.Add(2 * 24 * time.Hour))
	event, threshold, ok = reminderEvent(z, thresholds, now)
	if !ok || event != "expiry" || threshold != 3 {
		t.Fatalf("got event=%q threshold=%d ok=%v, want expiry/3/true", event, threshold, ok)
	}
	z.Registration.ExpiresAt = timePtr(now.Add(-time.Hour))
	event, threshold, ok = reminderEvent(z, thresholds, now)
	if !ok || event != "expired" || threshold != 0 {
		t.Fatalf("got event=%q threshold=%d ok=%v, want expired/0/true", event, threshold, ok)
	}
	z.ReminderDays = 5
	z.Registration.ExpiresAt = timePtr(now.Add(4 * 24 * time.Hour))
	event, threshold, ok = reminderEvent(z, thresholds, now)
	if !ok || event != "expiry" || threshold != 5 {
		t.Fatalf("zone override got event=%q threshold=%d ok=%v, want expiry/5/true", event, threshold, ok)
	}
	z.ReminderDays = 0
	z.Registration.ExpiresAt = nil
	if _, _, ok := reminderEvent(z, thresholds, now); ok {
		t.Fatal("nil expiry should not trigger reminder")
	}
}

func TestFetchRDAPRegistration(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/domain/example.com" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/rdap+json")
		_, _ = w.Write([]byte(`{
			"ldhName": "example.com",
			"events": [
				{"eventAction": "registration", "eventDate": "2020-01-02T03:04:05Z"},
				{"eventAction": "expiration", "eventDate": "2027-01-02T03:04:05Z"}
			]
		}`))
	}))
	defer server.Close()
	old := rdapBaseURL
	rdapBaseURL = server.URL + "/domain/"
	defer func() { rdapBaseURL = old }()

	info, err := fetchRDAPRegistration(context.Background(), "Example.COM.")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Source != "rdap" || info.RegisteredAt == nil || info.ExpiresAt == nil {
		t.Fatalf("unexpected info: %+v", info)
	}
	if info.ExpiresAt.Year() != 2027 || info.RegisteredAt.Year() != 2020 {
		t.Fatalf("unexpected dates: %+v", info)
	}
}

func TestFetchRDAPRegistrationErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer server.Close()
	old := rdapBaseURL
	rdapBaseURL = server.URL + "/domain/"
	defer func() { rdapBaseURL = old }()
	if _, err := fetchRDAPRegistration(context.Background(), "missing.example"); err == nil {
		t.Fatal("expected error for 404")
	}
}

func TestMergeRegistrationInfoPreservesKnownDates(t *testing.T) {
	registered := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	expires := time.Date(2028, 4, 26, 7, 16, 23, 0, time.UTC)
	existing := RegistrationInfo{RegisteredAt: &registered, ExpiresAt: &expires, Source: "rdap"}

	onlyRegistered := RegistrationInfo{RegisteredAt: &registered, Source: "rdap"}
	merged := mergeRegistrationInfo(onlyRegistered, existing)
	if merged.ExpiresAt == nil || !merged.ExpiresAt.Equal(expires) {
		t.Fatalf("expiry should be preserved, got %+v", merged)
	}
	if merged.RegisteredAt == nil || !merged.RegisteredAt.Equal(registered) {
		t.Fatalf("registration should be preserved, got %+v", merged)
	}

	newExpires := time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC)
	onlyExpires := RegistrationInfo{ExpiresAt: &newExpires, Source: "whois"}
	merged = mergeRegistrationInfo(onlyExpires, existing)
	if merged.RegisteredAt == nil || !merged.RegisteredAt.Equal(registered) {
		t.Fatalf("registration should be preserved, got %+v", merged)
	}
	if merged.ExpiresAt == nil || !merged.ExpiresAt.Equal(newExpires) || merged.Source != "whois" {
		t.Fatalf("incoming expiry should win, got %+v", merged)
	}
}

func TestMergeRegistrationInfoDoesNotMixParentAndChildDates(t *testing.T) {
	registered := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	expires := time.Date(2028, 4, 26, 7, 16, 23, 0, time.UTC)
	child := RegistrationInfo{RegisteredAt: &registered, ExpiresAt: &expires, Source: "rdap"}

	parentPartial := RegistrationInfo{RegisteredAt: &registered, Source: "rdap-parent"}
	merged := mergeRegistrationInfo(parentPartial, child)
	if merged.ExpiresAt != nil {
		t.Fatalf("child expiry must not be relabeled as parent data, got %+v", merged)
	}
	if merged.RegisteredAt == nil || !merged.RegisteredAt.Equal(registered) {
		t.Fatalf("parent registration should be kept, got %+v", merged)
	}

	manual := RegistrationInfo{ExpiresAt: &expires, Source: "manual"}
	directPartial := RegistrationInfo{RegisteredAt: &registered, Source: "rdap"}
	merged = mergeRegistrationInfo(directPartial, manual)
	if merged.ExpiresAt != nil || merged.Source != "rdap" {
		t.Fatalf("manual expiry must not be relabeled as automatic data, got %+v", merged)
	}

	parentExisting := RegistrationInfo{RegisteredAt: &registered, ExpiresAt: &expires, Source: "rdap-parent"}
	parentWhoisPartial := RegistrationInfo{RegisteredAt: &registered, Source: "whois-parent"}
	merged = mergeRegistrationInfo(parentWhoisPartial, parentExisting)
	if merged.ExpiresAt == nil || !merged.ExpiresAt.Equal(expires) || merged.Source != "whois-parent" {
		t.Fatalf("partial parent response may reuse parent dates, got %+v", merged)
	}
}

func TestFetchRegistrationDigitalPlatSubdomain(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/domain/whut.dpdns.org" {
			http.NotFound(w, r)
			return
		}
		if !strings.Contains(r.Header.Get("User-Agent"), "Mozilla/5.0") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/rdap+json")
		_, _ = w.Write([]byte(`{
			"ldhName": "whut.dpdns.org",
			"events": [
				{"eventAction": "registration", "eventDate": "2024-08-23T00:00:00Z"},
				{"eventAction": "expiration", "eventDate": "2027-08-23T00:00:00Z"}
			]
		}`))
	}))
	defer server.Close()
	old := rdapDigitalPlatBaseURL
	rdapDigitalPlatBaseURL = server.URL + "/domain/"
	defer func() { rdapDigitalPlatBaseURL = old }()

	info, err := fetchRegistration(context.Background(), "whut.dpdns.org")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Source != "rdap" || info.ExpiresAt == nil || info.ExpiresAt.Year() != 2027 {
		t.Fatalf("unexpected info: %+v", info)
	}
}

func TestFetchRegistrationDigitalPlatFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/digital/domain/whut.dpdns.org":
			http.Error(w, "upstream error", http.StatusBadGateway)
		case "/public/domain/whut.dpdns.org":
			if strings.Contains(r.Header.Get("User-Agent"), "Mozilla/5.0") {
				t.Errorf("public RDAP fallback should use the standard user agent, got %q", r.Header.Get("User-Agent"))
			}
			w.Header().Set("Content-Type", "application/rdap+json")
			_, _ = w.Write([]byte(`{
				"ldhName": "whut.dpdns.org",
				"events": [
					{"eventAction": "registration", "eventDate": "2024-08-23T00:00:00Z"},
					{"eventAction": "expiration", "eventDate": "2027-08-23T00:00:00Z"}
				]
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	oldBase, oldDigitalPlat := rdapBaseURL, rdapDigitalPlatBaseURL
	rdapBaseURL = server.URL + "/public/domain/"
	rdapDigitalPlatBaseURL = server.URL + "/digital/domain/"
	defer func() {
		rdapBaseURL, rdapDigitalPlatBaseURL = oldBase, oldDigitalPlat
	}()

	info, err := fetchRegistration(context.Background(), "whut.dpdns.org")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Source != "rdap" || info.ExpiresAt == nil || info.ExpiresAt.Year() != 2027 {
		t.Fatalf("unexpected info: %+v", info)
	}
}

func TestFetchRegistrationParentFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rdap+json")
		switch r.URL.Path {
		case "/domain/eu.org":
			_, _ = w.Write([]byte(`{"ldhName":"eu.org","events":[{"eventAction":"registration","eventDate":"1995-08-09T04:00:00Z"},{"eventAction":"expiration","eventDate":"2030-08-08T04:00:00Z"}]}`))
		case "/domain/de5.net":
			_, _ = w.Write([]byte(`{"ldhName":"de5.net","events":[{"eventAction":"registration","eventDate":"2024-11-29T05:08:08Z"},{"eventAction":"expiration","eventDate":"2028-11-29T05:08:08Z"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	old := rdapBaseURL
	rdapBaseURL = server.URL + "/domain/"
	defer func() { rdapBaseURL = old }()

	euInfo, err := fetchRegistration(context.Background(), "qingyang.eu.org")
	if err != nil {
		t.Fatalf("eu.org fallback error: %v", err)
	}
	if euInfo.Source != "rdap-parent" || euInfo.ExpiresAt == nil || euInfo.ExpiresAt.Year() != 2030 {
		t.Fatalf("unexpected eu.org info: %+v", euInfo)
	}
	de5Info, err := fetchRegistration(context.Background(), "qingyang.de5.net")
	if err != nil {
		t.Fatalf("de5.net fallback error: %v", err)
	}
	if de5Info.Source != "rdap-parent" || de5Info.ExpiresAt == nil || de5Info.ExpiresAt.Year() != 2028 {
		t.Fatalf("unexpected de5.net info: %+v", de5Info)
	}
}

func TestRegistrationParentFallbackResolution(t *testing.T) {
	if got := registrationParentFallback("qingyang.eu.org"); got != "eu.org" {
		t.Fatalf("parent fallback = %q, want eu.org", got)
	}
	if got := registrationParentFallback("qingyang.de5.net"); got != "de5.net" {
		t.Fatalf("parent fallback = %q, want de5.net", got)
	}
	if got := registrationParentFallback("eu.org"); got != "" {
		t.Fatalf("root suffix should not fall back, got %q", got)
	}
	if !isDigitalPlatRDAPDomain("whut.dpdns.org") || !isDigitalPlatRDAPDomain("lius.xx.kg") {
		t.Fatal("DigitalPlat suffixes should use the dedicated RDAP endpoint")
	}
	if isDigitalPlatRDAPDomain("example.org") {
		t.Fatal("unrelated domain should not use DigitalPlat RDAP")
	}
}
