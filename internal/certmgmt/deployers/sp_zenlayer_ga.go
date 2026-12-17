package deployers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	dplyimpl "qingyu-certdns/pkg/core/deployer/providers/zenlayer-ga"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	Registries.MustRegister(domain.DeploymentProviderTypeZenlayerGA, func(options *ProviderFactoryOptions) (core.Deployer, error) {
		credentials := domain.AccessConfigForZenlayer{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		provider, err := dplyimpl.NewDeployer(&dplyimpl.DeployerConfig{
			AccessKeyId:       credentials.AccessKeyId,
			AccessKeyPassword: credentials.AccessKeyPassword,
			ResourceGroupId:   credentials.ResourceGroupId,
			DeployTarget:      xmaps.GetString(options.ProviderExtendedConfig, "deployTarget"),
			AcceleratorId:     xmaps.GetString(options.ProviderExtendedConfig, "acceleratorId"),
			CertificateId:     xmaps.GetString(options.ProviderExtendedConfig, "certificateId"),
		})
		return provider, err
	})
}
