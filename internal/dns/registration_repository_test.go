package dns

import (
	"context"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"

	_ "qingyu-certdns/migrations"
)

func newDNSRepositoryTestApp(t *testing.T) (*DnsRepository, *DnsZone) {
	t.Helper()
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })
	if err := app.RunAppMigrations(); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	repo := NewDnsRepositoryWithDB(app.DB())
	now := time.Now().UTC()
	expires := time.Date(2028, 4, 26, 7, 16, 23, 0, time.UTC)
	zone := &DnsZone{
		ID: "zone-registration-test", AccountID: "account", AccessID: "access",
		Name: "example.test", ExternalID: "remote", Version: 1, State: "active",
		CreatedAt: now, UpdatedAt: now, ManagedAt: now,
		Registration: RegistrationInfo{Source: "rdap", ExpiresAt: &expires},
	}
	if err := repo.InsertZone(context.Background(), zone); err != nil {
		t.Fatalf("insert zone: %v", err)
	}
	return repo, zone
}

func TestUpdateZoneRegistrationPreservesPartialDates(t *testing.T) {
	repo, zone := newDNSRepositoryTestApp(t)
	ctx := context.Background()
	now := time.Now().UTC()
	registered := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)

	updated, err := repo.UpdateZoneRegistration(ctx, zone.ID, RegistrationInfo{
		RegisteredAt: &registered,
		Source:       "rdap",
		CheckedAt:    &now,
	}, now, true)
	if err != nil {
		t.Fatalf("update registration: %v", err)
	}
	if !updated {
		t.Fatal("expected registration update")
	}

	saved, err := repo.GetZone(ctx, zone.ID)
	if err != nil {
		t.Fatalf("get zone: %v", err)
	}
	if saved.Registration.ExpiresAt == nil || !saved.Registration.ExpiresAt.Equal(time.Date(2028, 4, 26, 7, 16, 23, 0, time.UTC)) {
		t.Fatalf("existing expiry erased: %+v", saved.Registration)
	}
	if saved.Registration.RegisteredAt == nil || !saved.Registration.RegisteredAt.Equal(registered) {
		t.Fatalf("registration date not saved: %+v", saved.Registration)
	}
}

func TestRefreshManagedZoneRegistrationPreservesConcurrentManual(t *testing.T) {
	repo, zone := newDNSRepositoryTestApp(t)
	ctx := context.Background()
	service := NewDnsService(repo, nil)
	manualExpires := time.Date(2035, 1, 1, 0, 0, 0, 0, time.UTC)
	service.fetchRegistration = func(ctx context.Context, _ string) (*RegistrationInfo, error) {
		current, err := repo.GetZone(ctx, zone.ID)
		if err != nil {
			t.Fatal(err)
		}
		current.Registration = RegistrationInfo{Source: "manual", ExpiresAt: &manualExpires}
		current.Version++
		if err := repo.UpdateZone(ctx, current); err != nil {
			t.Fatal(err)
		}
		remoteExpires := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
		return &RegistrationInfo{Source: "whois", ExpiresAt: &remoteExpires}, nil
	}

	service.refreshManagedZoneRegistration(ctx, &Actor{Type: "system"}, zone)

	saved, err := repo.GetZone(ctx, zone.ID)
	if err != nil {
		t.Fatalf("get zone: %v", err)
	}
	if saved.Registration.Source != "manual" || saved.Registration.ExpiresAt == nil || !saved.Registration.ExpiresAt.Equal(manualExpires) {
		t.Fatalf("manual registration overwritten: %+v", saved.Registration)
	}
}
