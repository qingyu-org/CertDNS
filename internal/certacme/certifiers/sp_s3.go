package certifiers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/pkg/core"
	chlgimpl "qingyu-certdns/pkg/core/certifier/challengers/http01/s3"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	ACMEHttp01Registries.MustRegister(domain.ACMEHttp01ProviderTypeS3, func(options *ProviderFactoryOptions) (core.ACMEChallenger, error) {
		credentials := domain.AccessConfigForS3{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		provider, err := chlgimpl.NewChallenger(&chlgimpl.ChallengerConfig{
			Endpoint:                 credentials.Endpoint,
			AccessKey:                credentials.AccessKey,
			SecretKey:                credentials.SecretKey,
			SignatureVersion:         credentials.SignatureVersion,
			UsePathStyle:             credentials.UsePathStyle,
			AllowInsecureConnections: credentials.AllowInsecureConnections,
			Region:                   xmaps.GetString(options.ProviderExtendedConfig, "region"),
			Bucket:                   xmaps.GetString(options.ProviderExtendedConfig, "bucket"),
		})
		return provider, err
	})
}
