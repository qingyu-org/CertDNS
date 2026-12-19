package migrations

import (
	_ "embed"
	"errors"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// baselineCollectionsJSON is the consolidated final schema of all migrations
// listed in baselineIncludedMigrations. Generate it from a database that ran
// the legacy migration chain whenever the baseline is refreshed.
//
//go:embed baseline_collections.json
var baselineCollectionsJSON []byte

const baselineMigrationFile = "0000000000_baseline.go"

// baselineIncludedMigrations lists the migrations whose changes are already
// part of baselineCollectionsJSON and qdns_schema.go. Migrations added later
// are intentionally omitted so fresh installations still apply them as normal
// upgrades.
var baselineIncludedMigrations = []string{
	"1757476800_upgrade_v0.4.0.go",
	"1757476801_initialize_v0.4.0.go",
	"1760486400_upgrade_v0.4.1.go",
	"1762142400_upgrade_v0.4.3.go",
	"1762516800_upgrade_v0.4.4.go",
	"1763373600_upgrade_v0.4.5.go",
	"1763640000_upgrade_v0.4.6.go",
	"1766592000_upgrade_v0.4.11.go",
	"1766800800_upgrade_v0.4.12.go",
	"1767024000_upgrade_v0.4.13.go",
	"1768363200_upgrade_v0.4.14.go",
	"1769313600_upgrade_v0.4.15.go",
	"1779206400_upgrade_v0.4.23.go",
	"1780934400_upgrade_v0.4.25.go",
	"1785384000_upgrade_v0.4.29.go",
	"1788364800_upgrade_v0.4.33.go",
	"1797652800_upgrade_v0.4.41.go",
	"1797552000_init_dns_management.go",
}

func init() {
	m.Register(func(app core.App) error {
		fresh, err := isFreshDatabase(app)
		if err != nil {
			return err
		}
		if !fresh {
			return nil
		}
		if err := app.ImportCollectionsByMarshaledJSON(baselineCollectionsJSON, false); err != nil {
			return err
		}
		if err := ensureDNSManagementSchema(app); err != nil {
			return err
		}
		if err := ensureInitialSuperuser(app); err != nil {
			return err
		}
		return markBaselineMigrationsApplied(app)
	}, func(app core.App) error {
		return errors.ErrUnsupported
	}, baselineMigrationFile)
}

// isFreshDatabase reports whether no CertDNS/Certimate application migration
// has been applied yet. PocketBase system migrations have already run and
// create a default `users` collection, so migration history is the reliable
// signal instead of collection count.
func isFreshDatabase(app core.App) (bool, error) {
	for _, item := range core.AppMigrations.Items() {
		if item.File == baselineMigrationFile {
			continue
		}
		var exists int
		err := app.DB().NewQuery("SELECT (1) FROM _migrations WHERE file = {:file} LIMIT 1").
			Bind(dbx.Params{"file": item.File}).
			Row(&exists)
		if err == nil && exists > 0 {
			return false, nil
		}
	}
	// Guard against legacy/partially initialized databases whose old migration
	// markers were cleaned: PocketBase bootstrap only creates the default
	// `users` collection, every CertDNS installation has additional collections.
	var existing int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM _collections WHERE system = 0 AND name != 'users'").Row(&existing); err != nil {
		return false, err
	}
	return existing == 0, nil
}

// markBaselineMigrationsApplied records every migration represented by the
// baseline as applied so PocketBase skips replaying the legacy upgrade chain.
func markBaselineMigrationsApplied(app core.App) error {
	applied := time.Now().UnixMicro()
	for _, file := range baselineIncludedMigrations {
		if file == baselineMigrationFile {
			continue
		}
		if _, err := app.DB().NewQuery("INSERT OR IGNORE INTO _migrations (file, applied) VALUES ({:file}, {:applied})").
			Bind(dbx.Params{"file": file, "applied": applied}).Execute(); err != nil {
			return err
		}
	}
	return nil
}
