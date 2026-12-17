package deployers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	dplyimpl "qingyu-certdns/pkg/core/deployer/providers/ucloud-upathx"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	Registries.MustRegister(domain.DeploymentProviderTypeUCloudUPathX, func(options *ProviderFactoryOptions) (core.Deployer, error) {
		credentials := domain.AccessConfigForUCloud{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		provider, err := dplyimpl.NewDeployer(&dplyimpl.DeployerConfig{
			PublicKey:     credentials.PublicKey,
			PrivateKey:    credentials.PrivateKey,
			ProjectId:     credentials.ProjectId,
			Endpoint:      xmaps.GetString(options.ProviderExtendedConfig, "endpoint"),
			AcceleratorId: xmaps.GetString(options.ProviderExtendedConfig, "acceleratorId"),
			ListenerPort:  xmaps.GetInt32(options.ProviderExtendedConfig, "listenerPort"),
		})
		return provider, err
	})
}
