package deployers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	dplyimpl "qingyu-certdns/pkg/core/deployer/providers/googlecloud-certificatemanager"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	Registries.MustRegister(domain.DeploymentProviderTypeGoogleCloudCertificateManager, func(options *ProviderFactoryOptions) (core.Deployer, error) {
		credentials := domain.AccessConfigForGoogleCloud{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		provider, err := dplyimpl.NewDeployer(&dplyimpl.DeployerConfig{
			ProjectId:         credentials.ProjectId,
			ServiceAccountKey: credentials.ServiceAccountKey,
		})
		return provider, err
	})
}
