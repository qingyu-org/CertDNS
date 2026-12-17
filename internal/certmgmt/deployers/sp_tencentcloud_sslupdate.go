package deployers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	dplyimpl "qingyu-certdns/pkg/core/deployer/providers/tencentcloud-ssl-update"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	Registries.MustRegister(domain.DeploymentProviderTypeTencentCloudSSLUpdate, func(options *ProviderFactoryOptions) (core.Deployer, error) {
		credentials := domain.AccessConfigForTencentCloud{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		provider, err := dplyimpl.NewDeployer(&dplyimpl.DeployerConfig{
			SecretId:         credentials.SecretId,
			SecretKey:        credentials.SecretKey,
			ProjectId:        credentials.ProjectId,
			Endpoint:         xmaps.GetString(options.ProviderExtendedConfig, "endpoint"),
			CertificateId:    xmaps.GetString(options.ProviderExtendedConfig, "certificateId"),
			ResourceRegions:  xmaps.GetStringsBySplit(options.ProviderExtendedConfig, "resourceRegions", ";"),
			ResourceProducts: xmaps.GetStringsBySplit(options.ProviderExtendedConfig, "resourceProducts", ";"),
			IsReplaced:       xmaps.GetBool(options.ProviderExtendedConfig, "isReplaced"),
		})
		return provider, err
	})
}
