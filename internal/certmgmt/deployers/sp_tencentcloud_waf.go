package deployers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	dplyimpl "qingyu-certdns/pkg/core/deployer/providers/tencentcloud-waf"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	Registries.MustRegister(domain.DeploymentProviderTypeTencentCloudWAF, func(options *ProviderFactoryOptions) (core.Deployer, error) {
		credentials := domain.AccessConfigForTencentCloud{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		provider, err := dplyimpl.NewDeployer(&dplyimpl.DeployerConfig{
			SecretId:   credentials.SecretId,
			SecretKey:  credentials.SecretKey,
			ProjectId:  credentials.ProjectId,
			Endpoint:   xmaps.GetString(options.ProviderExtendedConfig, "endpoint"),
			Region:     xmaps.GetString(options.ProviderExtendedConfig, "region"),
			InstanceId: xmaps.GetString(options.ProviderExtendedConfig, "instanceId"),
			Domain:     xmaps.GetString(options.ProviderExtendedConfig, "domain"),
			DomainId:   xmaps.GetString(options.ProviderExtendedConfig, "domainId"),
		})
		return provider, err
	})
}
