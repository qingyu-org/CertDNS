package certifiers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	chlgimpl "qingyu-certdns/pkg/core/certifier/challengers/dns01/acmehttpreq"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	ACMEDns01Registries.MustRegister(domain.ACMEDns01ProviderTypeACMEHttpReq, func(options *ProviderFactoryOptions) (core.ACMEChallenger, error) {
		credentials := domain.AccessConfigForACMEHttpReq{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		provider, err := chlgimpl.NewChallenger(&chlgimpl.ChallengerConfig{
			Endpoint:              credentials.Endpoint,
			Mode:                  credentials.Mode,
			Username:              credentials.Username,
			Password:              credentials.Password,
			DnsPropagationTimeout: options.DnsPropagationTimeout,
		})
		return provider, err
	})
}
