package deployers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	dplyimpl "qingyu-certdns/pkg/core/deployer/providers/netlify"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	Registries.MustRegister(domain.DeploymentProviderTypeNetlify, func(options *ProviderFactoryOptions) (core.Deployer, error) {
		credentials := domain.AccessConfigForNetlify{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		provider, err := dplyimpl.NewDeployer(&dplyimpl.DeployerConfig{
			ApiToken:     credentials.ApiToken,
			DeployTarget: xmaps.GetString(options.ProviderExtendedConfig, "deployTarget"),
			SiteId:       xmaps.GetString(options.ProviderExtendedConfig, "siteId"),
		})
		return provider, err
	})
}
