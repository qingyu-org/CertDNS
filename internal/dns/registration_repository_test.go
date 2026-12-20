package dns

import (
	"context"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"qingyu-certdns/internal/domain"
	_ "qingyu-certdns/migrations"
)

type testAccessRepository struct{}

func (testAccessRepository) GetById(context.Context, string) (*domain.Access, error) {
	return nil, domain.ErrRecordNotFound
}

func (testAccessRepository) ListActive(context.Context) ([]*domain.Access, error) {
	return nil, nil
}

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

	updated, err := repo.UpdateZoneRegistration(ctx, zone.ID, ZoneRegistrationUpdate{
		Registration: RegistrationInfo{
			RegisteredAt: &registered,
			Source:       "rdap",
			CheckedAt:    &now,
		},
		UpdatedAt:      now,
		PreserveManual: true,
	})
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

func TestRunRDAPRefreshParentPartialClearsChildDates(t *testing.T) {
	repo, zone := newDNSRepositoryTestApp(t)
	ctx := context.Background()
	service := NewDnsService(repo, nil)
	parentRegistered := time.Date(1995, 8, 9, 0, 0, 0, 0, time.UTC)
	service.fetchRegistration = func(context.Context, string) (*RegistrationInfo, error) {
		return &RegistrationInfo{Source: "rdap-parent", RegisteredAt: &parentRegistered}, nil
	}

	checked, updated, failed := service.RunRDAPRefresh(ctx)
	if checked != 1 || updated != 1 || failed != 0 {
		t.Fatalf("unexpected refresh counts: checked=%d updated=%d failed=%d", checked, updated, failed)
	}

	saved, err := repo.GetZone(ctx, zone.ID)
	if err != nil {
		t.Fatalf("get zone: %v", err)
	}
	if saved.Registration.Source != "rdap-parent" {
		t.Fatalf("source = %q, want rdap-parent", saved.Registration.Source)
	}
	if saved.Registration.RegisteredAt == nil || !saved.Registration.RegisteredAt.Equal(parentRegistered) {
		t.Fatalf("parent registration date not saved: %+v", saved.Registration)
	}
	if saved.Registration.ExpiresAt != nil {
		t.Fatalf("stale child expiry kept under parent source: %+v", saved.Registration)
	}
}

func TestRefreshRDAPParentPartialClearsChildDates(t *testing.T) {
	repo, zone := newDNSRepositoryTestApp(t)
	ctx := context.Background()
	service := NewDnsService(repo, testAccessRepository{})
	parentRegistered := time.Date(1995, 8, 9, 0, 0, 0, 0, time.UTC)
	service.fetchRegistration = func(context.Context, string) (*RegistrationInfo, error) {
		return &RegistrationInfo{Source: "rdap-parent", RegisteredAt: &parentRegistered}, nil
	}

	updated, err := service.UpdateZone(ctx, Actor{Type: "web", ID: "test"}, zone.ID, UpdateZoneRequest{RefreshRDAP: true})
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if updated.Registration.Source != "rdap-parent" || updated.Registration.RegisteredAt == nil || !updated.Registration.RegisteredAt.Equal(parentRegistered) {
		t.Fatalf("parent registration not applied: %+v", updated.Registration)
	}
	if updated.Registration.ExpiresAt != nil {
		t.Fatalf("stale child expiry kept under parent source: %+v", updated.Registration)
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

func TestManualRegistrationDisablesAutomaticRefresh(t *testing.T) {
	repo, zone := newDNSRepositoryTestApp(t)
	ctx := context.Background()
	service := NewDnsService(repo, testAccessRepository{})
	calls := 0
	service.fetchRegistration = func(context.Context, string) (*RegistrationInfo, error) {
		calls++
		registered := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
		expires := time.Date(2029, 1, 2, 3, 4, 5, 0, time.UTC)
		return &RegistrationInfo{Source: "rdap", RegisteredAt: &registered, ExpiresAt: &expires}, nil
	}
	actor := Actor{Type: "web", ID: "test"}
	previousCheck := time.Now().UTC().Add(-time.Hour)
	zone.Registration.CheckedAt = &previousCheck
	if err := repo.UpdateZone(ctx, zone); err != nil {
		t.Fatalf("seed checkedAt: %v", err)
	}
	registeredInput := "2030-01-01T00:00:00Z"
	expiresInput := "2031-01-01T00:00:00Z"

	updated, err := service.UpdateZone(ctx, actor, zone.ID, UpdateZoneRequest{Registration: &RegistrationInput{
		RegisteredAt: &registeredInput,
		ExpiresAt:    &expiresInput,
	}})
	if err != nil {
		t.Fatalf("manual update: %v", err)
	}
	if updated.Registration.Source != "manual" || updated.Registration.ExpiresAt == nil || updated.Registration.ExpiresAt.Year() != 2031 || updated.Registration.CheckedAt != nil {
		t.Fatalf("manual registration not applied: %+v", updated.Registration)
	}

	checked, _, _ := service.RunRDAPRefresh(ctx)
	if checked != 0 || calls != 0 {
		t.Fatalf("manual zone should be skipped by automatic refresh: checked=%d calls=%d", checked, calls)
	}

	restored, err := service.UpdateZone(ctx, actor, zone.ID, UpdateZoneRequest{RefreshRDAP: true})
	if err != nil {
		t.Fatalf("restore automatic: %v", err)
	}
	if calls != 1 || restored.Registration.Source != "rdap" || restored.Registration.ExpiresAt == nil || restored.Registration.ExpiresAt.Year() != 2029 || restored.Registration.CheckedAt == nil {
		t.Fatalf("automatic refresh not restored: calls=%d registration=%+v", calls, restored.Registration)
	}
}
