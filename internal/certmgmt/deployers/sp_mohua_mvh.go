package deployers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	dplyimpl "qingyu-certdns/pkg/core/deployer/providers/mohua-mvh"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	Registries.MustRegister(domain.DeploymentProviderTypeMohuaMVH, func(options *ProviderFactoryOptions) (core.Deployer, error) {
		credentials := domain.AccessConfigForMohua{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		provider, err := dplyimpl.NewDeployer(&dplyimpl.DeployerConfig{
			Username:    credentials.Username,
			ApiPassword: credentials.ApiPassword,
			HostId:      xmaps.GetString(options.ProviderExtendedConfig, "hostId"),
			DomainId:    xmaps.GetInt64(options.ProviderExtendedConfig, "domainId"),
		})
		return provider, err
	})
}
