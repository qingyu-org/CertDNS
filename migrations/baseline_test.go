package migrations

import (
	"testing"

	"github.com/pocketbase/pocketbase/core"
)

func TestBaselineFreshDatabaseSkipsLegacyMigrations(t *testing.T) {
	registered := map[string]bool{}
	for _, item := range core.AppMigrations.Items() {
		registered[item.File] = true
	}
	for _, file := range baselineIncludedMigrations {
		if !registered[file] {
			t.Fatalf("baseline references unregistered migration %q", file)
		}
	}

	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })
	if err := app.RunAppMigrations(); err != nil {
		t.Fatalf("run app migrations: %v", err)
	}
	applied, err := core.NewMigrationsRunner(app, core.AppMigrations).Up()
	if err != nil {
		t.Fatalf("second migration run: %v", err)
	}
	if len(applied) != 0 {
		t.Fatalf("fresh database should not run legacy migrations, got %v", applied)
	}

	collections, err := app.FindAllCollections()
	if err != nil {
		t.Fatalf("find collections: %v", err)
	}
	appCollections := 0
	for _, collection := range collections {
		if !collection.System {
			appCollections++
		}
	}
	if appCollections != 9 {
		t.Fatalf("app collections = %d, want 9", appCollections)
	}

	var qdnsTables, superusers int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name LIKE 'qdns_%'").Row(&qdnsTables); err != nil {
		t.Fatalf("count qdns tables: %v", err)
	}
	if qdnsTables != 6 {
		t.Fatalf("qdns tables = %d, want 6", qdnsTables)
	}
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM _superusers").Row(&superusers); err != nil {
		t.Fatalf("count superusers: %v", err)
	}
	if superusers != 1 {
		t.Fatalf("superusers = %d, want 1", superusers)
	}
}
