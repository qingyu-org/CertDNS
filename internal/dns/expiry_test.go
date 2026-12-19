package dns

import (
	"context"
	"net/http"
	"net/http/httptest"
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
