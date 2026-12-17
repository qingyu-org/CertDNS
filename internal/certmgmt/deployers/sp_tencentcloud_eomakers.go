package deployers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	dplyimpl "qingyu-certdns/pkg/core/deployer/providers/tencentcloud-eomakers"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	Registries.MustRegister(
		domain.DeploymentProviderTypeTencentCloudEOMakers,
		func(options *ProviderFactoryOptions) (core.Deployer, error) {
			credentials := domain.AccessConfigForTencentCloud{}
			if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
				return nil, fmt.Errorf("failed to populate provider access config: %w", err)
			}

			provider, err := dplyimpl.NewDeployer(&dplyimpl.DeployerConfig{
				SecretId:           credentials.SecretId,
				SecretKey:          credentials.SecretKey,
				ProjectId:          credentials.ProjectId,
				Endpoint:           xmaps.GetString(options.ProviderExtendedConfig, "endpoint"),
				MakersApiToken:     xmaps.GetString(options.ProviderExtendedConfig, "apiToken"),
				MakersProjectId:    xmaps.GetString(options.ProviderExtendedConfig, "projectId"),
				DomainMatchPattern: xmaps.GetString(options.ProviderExtendedConfig, "domainMatchPattern"),
				Domains:            xmaps.GetStringsBySplit(options.ProviderExtendedConfig, "domains", ";"),
				EnableMultipleSSL:  xmaps.GetBool(options.ProviderExtendedConfig, "enableMultipleSSL"),
			})
			return provider, err
		})
}
