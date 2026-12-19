package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		return ensureDNSManagementSchema(app)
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
