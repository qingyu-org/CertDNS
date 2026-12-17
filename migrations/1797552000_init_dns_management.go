package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		statements := []string{
			`CREATE TABLE IF NOT EXISTS qdns_account (
				id TEXT PRIMARY KEY,
				access_id TEXT NOT NULL UNIQUE,
				enabled INTEGER NOT NULL DEFAULT 1,
				last_discovery_at TEXT NOT NULL DEFAULT '',
				last_sync_at TEXT NOT NULL DEFAULT '',
				last_error_key TEXT NOT NULL DEFAULT '',
				created_at TEXT NOT NULL,
				updated_at TEXT NOT NULL
			)`,
			`CREATE TABLE IF NOT EXISTS qdns_zone (
				id TEXT PRIMARY KEY,
				account_id TEXT NOT NULL,
				access_id TEXT NOT NULL,
				provider_key TEXT NOT NULL,
				external_id TEXT NOT NULL,
				name TEXT NOT NULL,
				state TEXT NOT NULL DEFAULT 'active',
				record_count INTEGER NOT NULL DEFAULT 0,
				snapshot_version INTEGER NOT NULL DEFAULT 0,
				last_sync_at TEXT NOT NULL DEFAULT '',
				last_error_key TEXT NOT NULL DEFAULT '',
				nameservers TEXT NOT NULL DEFAULT '[]',
				remote_created_at TEXT NOT NULL DEFAULT '',
				registered_at TEXT NOT NULL DEFAULT '',
				expires_at TEXT NOT NULL DEFAULT '',
				registration_source TEXT NOT NULL DEFAULT 'unknown',
				registration_checked_at TEXT NOT NULL DEFAULT '',
				registration_locked INTEGER NOT NULL DEFAULT 0,
				reminder_enabled INTEGER NOT NULL DEFAULT 1,
				reminder_days INTEGER NOT NULL DEFAULT 0,
				remark TEXT NOT NULL DEFAULT '',
				managed_at TEXT NOT NULL,
				version INTEGER NOT NULL DEFAULT 1,
				created_at TEXT NOT NULL,
				updated_at TEXT NOT NULL,
				UNIQUE(account_id, external_id)
			)`,
			`CREATE INDEX IF NOT EXISTS idx_qdns_zone_account ON qdns_zone(account_id)`,
			`CREATE INDEX IF NOT EXISTS idx_qdns_zone_name ON qdns_zone(name)`,
			`CREATE TABLE IF NOT EXISTS qdns_record (
				id TEXT PRIMARY KEY,
				zone_id TEXT NOT NULL,
				external_id TEXT NOT NULL,
				name TEXT NOT NULL,
				fqdn TEXT NOT NULL,
				type TEXT NOT NULL,
				value TEXT NOT NULL DEFAULT '',
				ttl INTEGER NOT NULL DEFAULT 0,
				priority INTEGER,
				weight INTEGER,
				port INTEGER,
				line_id TEXT NOT NULL DEFAULT '',
				line_name TEXT NOT NULL DEFAULT '',
				enabled INTEGER NOT NULL DEFAULT 1,
				proxied INTEGER,
				proxiable INTEGER NOT NULL DEFAULT 0,
				remark TEXT NOT NULL DEFAULT '',
				read_only INTEGER NOT NULL DEFAULT 0,
				read_only_reason TEXT NOT NULL DEFAULT '',
				fingerprint TEXT NOT NULL DEFAULT '',
				version INTEGER NOT NULL DEFAULT 1,
				observed_at TEXT NOT NULL,
				UNIQUE(zone_id, external_id)
			)`,
			`CREATE INDEX IF NOT EXISTS idx_qdns_record_zone ON qdns_record(zone_id)`,
			`CREATE INDEX IF NOT EXISTS idx_qdns_record_type ON qdns_record(zone_id, type)`,
			`CREATE TABLE IF NOT EXISTS qdns_audit (
				id TEXT PRIMARY KEY,
				occurred_at TEXT NOT NULL,
				actor_type TEXT NOT NULL DEFAULT '',
				actor_id TEXT NOT NULL DEFAULT '',
				actor_label TEXT NOT NULL DEFAULT '',
				action TEXT NOT NULL,
				source TEXT NOT NULL DEFAULT 'web',
				account_id TEXT NOT NULL DEFAULT '',
				zone_id TEXT NOT NULL DEFAULT '',
				zone_name TEXT NOT NULL DEFAULT '',
				record_id TEXT NOT NULL DEFAULT '',
				record_name TEXT NOT NULL DEFAULT '',
				record_type TEXT NOT NULL DEFAULT '',
				record_value TEXT NOT NULL DEFAULT '',
				result TEXT NOT NULL DEFAULT 'success',
				error_key TEXT NOT NULL DEFAULT '',
				error_message TEXT NOT NULL DEFAULT '',
				detail TEXT NOT NULL DEFAULT '',
				request_id TEXT NOT NULL DEFAULT ''
			)`,
			`CREATE INDEX IF NOT EXISTS idx_qdns_audit_occurred ON qdns_audit(occurred_at)`,
			`CREATE INDEX IF NOT EXISTS idx_qdns_audit_zone ON qdns_audit(zone_id, occurred_at)`,
			`CREATE INDEX IF NOT EXISTS idx_qdns_audit_action ON qdns_audit(action)`,
			`CREATE TABLE IF NOT EXISTS qdns_notification (
				id TEXT PRIMARY KEY,
				zone_id TEXT NOT NULL,
				event_type TEXT NOT NULL,
				threshold_days INTEGER NOT NULL DEFAULT 0,
				dedupe_key TEXT NOT NULL UNIQUE,
				channel TEXT NOT NULL DEFAULT '',
				result TEXT NOT NULL DEFAULT 'success',
				error_message TEXT NOT NULL DEFAULT '',
				sent_at TEXT NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_qdns_notification_zone ON qdns_notification(zone_id)`,
			`CREATE TABLE IF NOT EXISTS qdns_settings (
				id TEXT PRIMARY KEY,
				content TEXT NOT NULL,
				version INTEGER NOT NULL DEFAULT 1,
				updated_at TEXT NOT NULL
			)`,
		}
		for _, stmt := range statements {
			if _, err := app.DB().NewQuery(stmt).Execute(); err != nil {
				return err
			}
		}
		return nil
	}, func(app core.App) error {
		statements := []string{
			`DROP TABLE IF EXISTS qdns_notification`,
			`DROP TABLE IF EXISTS qdns_audit`,
			`DROP TABLE IF EXISTS qdns_record`,
			`DROP TABLE IF EXISTS qdns_zone`,
			`DROP TABLE IF EXISTS qdns_account`,
			`DROP TABLE IF EXISTS qdns_settings`,
		}
		for _, stmt := range statements {
			if _, err := app.DB().NewQuery(stmt).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
}
