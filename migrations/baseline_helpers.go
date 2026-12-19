package migrations

import (
	"os"
	"strings"

	"github.com/pocketbase/pocketbase/core"
)

// ensureInitialSuperuser creates the initial admin account when no superuser
// exists yet, mirroring the original v0.4.0 initialization migration.
func ensureInitialSuperuser(app core.App) error {

	collection, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		return err
	}

	records, err := app.FindAllRecords(collection)
	if err != nil {
		return err
	}

	if len(records) == 0 {
		envUsername := strings.TrimSpace(os.Getenv("CERTIMATE_ADMIN_USERNAME"))
		if envUsername == "" {
			envUsername = "admin@certimate.fun"
		}

		envPassword := strings.TrimSpace(os.Getenv("CERTIMATE_ADMIN_PASSWORD"))
		if envPassword == "" {
			envPassword = "1234567890"
		}

		record := core.NewRecord(collection)
		record.Set("email", envUsername)
		record.Set("password", envPassword)
		return app.Save(record)
	}

	return nil
}
