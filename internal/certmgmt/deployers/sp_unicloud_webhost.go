package deployers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	dplyimpl "qingyu-certdns/pkg/core/deployer/providers/unicloud-webhost"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	Registries.MustRegister(domain.DeploymentProviderTypeUniCloudWebHost, func(options *ProviderFactoryOptions) (core.Deployer, error) {
		credentials := domain.AccessConfigForUniCloud{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		provider, err := dplyimpl.NewDeployer(&dplyimpl.DeployerConfig{
			Username:      credentials.Username,
			Password:      credentials.Password,
			SpaceProvider: xmaps.GetString(options.ProviderExtendedConfig, "spaceProvider"),
			SpaceId:       xmaps.GetString(options.ProviderExtendedConfig, "spaceId"),
			Domain:        xmaps.GetString(options.ProviderExtendedConfig, "domain"),
		})
		return provider, err
	})
}
