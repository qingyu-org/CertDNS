package notifiers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	"qingyu-certdns/pkg/core/notifier/providers/matrix"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	Registries.MustRegister(domain.NotificationProviderTypeMatrix, func(options *ProviderFactoryOptions) (core.Notifier, error) {
		credentials := domain.AccessConfigForMatrix{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		provider, err := matrix.NewNotifier(&matrix.NotifierConfig{
			ServerUrl:   credentials.ServerUrl,
			UserId:      credentials.UserId,
			AccessToken: credentials.AccessToken,
			RoomId:      xmaps.GetOrDefaultString(options.ProviderExtendedConfig, "roomId", credentials.RoomId),
		})
		return provider, err
	})
}
