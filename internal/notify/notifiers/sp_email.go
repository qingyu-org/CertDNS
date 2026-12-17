package notifiers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	"qingyu-certdns/pkg/core/notifier/providers/email"
	ntfyimpl "qingyu-certdns/pkg/core/notifier/providers/email"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	Registries.MustRegister(domain.NotificationProviderTypeEmail, func(options *ProviderFactoryOptions) (core.Notifier, error) {
		credentials := domain.AccessConfigForEmail{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		provider, err := ntfyimpl.NewNotifier(&ntfyimpl.NotifierConfig{
			SmtpHost:                 credentials.SmtpHost,
			SmtpPort:                 credentials.SmtpPort,
			SmtpTls:                  credentials.SmtpTls,
			Username:                 credentials.Username,
			Password:                 credentials.Password,
			SenderAddress:            credentials.SenderAddress,
			SenderName:               credentials.SenderName,
			ReceiverAddress:          xmaps.GetOrDefaultString(options.ProviderExtendedConfig, "receiverAddress", credentials.ReceiverAddress),
			MessageFormat:            xmaps.GetOrDefaultString(options.ProviderExtendedConfig, "format", email.MESSAGE_FORMAT_PLAIN),
			AllowInsecureConnections: credentials.AllowInsecureConnections,
		})
		return provider, err
	})
}
