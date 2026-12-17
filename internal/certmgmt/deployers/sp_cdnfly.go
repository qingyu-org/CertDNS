package deployers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	dplyimpl "qingyu-certdns/pkg/core/deployer/providers/cdnfly"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	Registries.MustRegister(domain.DeploymentProviderTypeCdnfly, func(options *ProviderFactoryOptions) (core.Deployer, error) {
		credentials := domain.AccessConfigForCdnfly{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		deployer, err := dplyimpl.NewDeployer(&dplyimpl.DeployerConfig{
			ServerUrl:                credentials.ServerUrl,
			ApiKey:                   credentials.ApiKey,
			ApiSecret:                credentials.ApiSecret,
			AllowInsecureConnections: credentials.AllowInsecureConnections,
			DeployTarget:             xmaps.GetString(options.ProviderExtendedConfig, "deployTarget"),
			SiteId:                   xmaps.GetString(options.ProviderExtendedConfig, "siteId"),
			CertificateId:            xmaps.GetString(options.ProviderExtendedConfig, "certificateId"),
		})
		return deployer, err
	})
}
