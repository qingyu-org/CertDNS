package settings

import (
	"qingyu-certdns/internal/domain"
)

func Setup() {
	initPbSettings()

	registerSettingsStoreByName(domain.SettingsNameSSLProvider)
	registerSettingsStoreByName(domain.SettingsNamePersistence)
	registerSettingsRecordEvents()
}
