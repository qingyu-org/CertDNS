package deployers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	dplyimpl "qingyu-certdns/pkg/core/deployer/providers/linode-los"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	Registries.MustRegister(domain.DeploymentProviderTypeLinodeLOS, func(options *ProviderFactoryOptions) (core.Deployer, error) {
		credentials := domain.AccessConfigForLinode{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		provider, err := dplyimpl.NewDeployer(&dplyimpl.DeployerConfig{
			AccessToken: credentials.AccessToken,
			RegionId:    xmaps.GetString(options.ProviderExtendedConfig, "regionId"),
			Bucket:      xmaps.GetString(options.ProviderExtendedConfig, "bucket"),
		})
		return provider, err
	})
}
