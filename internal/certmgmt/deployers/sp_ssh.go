package deployers

import (
	"fmt"

	"qingyu-certdns/internal/domain"
	"qingyu-certdns/internal/repository"
	"qingyu-certdns/internal/tools/ssh"
	"qingyu-certdns/pkg/core"
	dplyimpl "qingyu-certdns/pkg/core/deployer/providers/ssh"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

func init() {
	Registries.MustRegister(domain.DeploymentProviderTypeSSH, func(options *ProviderFactoryOptions) (core.Deployer, error) {
		credentials := domain.AccessConfigForSSH{}
		if err := xmaps.Populate(options.ProviderAccessConfig, &credentials); err != nil {
			return nil, fmt.Errorf("failed to populate provider access config: %w", err)
		}

		hostKeyRepo := repository.NewSSHHostKeyRepository()
		jumpServers := make([]dplyimpl.ServerConfig, len(credentials.JumpServers))
		for i, jumpServer := range credentials.JumpServers {
			jumpServers[i] = dplyimpl.ServerConfig{
				SshHost: jumpServer.Host,
				SshHostKeyCallback: ssh.HostKeyCallback(
					jumpServer.HostKeyVerification, jumpServer.HostKeyFingerprint,
					hostKeyRepo, options.ProviderAccessId, i+1,
				),
				SshPort:           jumpServer.Port,
				SshAuthMethod:     jumpServer.AuthMethod,
				SshUsername:       jumpServer.Username,
				SshPassword:       jumpServer.Password,
				SshKey:            jumpServer.Key,
				SshKeyPassphrase:  jumpServer.KeyPassphrase,
				SshKeyCertificate: jumpServer.KeyCertificate,
			}
		}

		provider, err := dplyimpl.NewDeployer(&dplyimpl.DeployerConfig{
			ServerConfig: dplyimpl.ServerConfig{
				SshHost: credentials.Host,
				SshHostKeyCallback: ssh.HostKeyCallback(
					credentials.HostKeyVerification, credentials.HostKeyFingerprint,
					hostKeyRepo, options.ProviderAccessId, 0,
				),
				SshPort:           credentials.Port,
				SshAuthMethod:     credentials.AuthMethod,
				SshUsername:       credentials.Username,
				SshPassword:       credentials.Password,
				SshKey:            credentials.Key,
				SshKeyPassphrase:  credentials.KeyPassphrase,
				SshKeyCertificate: credentials.KeyCertificate,
			},
			JumpServers:                  jumpServers,
			UseSCP:                       xmaps.GetBool(options.ProviderExtendedConfig, "useSCP"),
			UseREPL:                      xmaps.GetBool(options.ProviderExtendedConfig, "useREPL"),
			PreCommand:                   xmaps.GetString(options.ProviderExtendedConfig, "preCommand"),
			PostCommand:                  xmaps.GetString(options.ProviderExtendedConfig, "postCommand"),
			FileFormat:                   xmaps.GetOrDefaultString(options.ProviderExtendedConfig, "fileFormat", dplyimpl.FILE_FORMAT_PEM),
			FilePathForKey:               xmaps.GetString(options.ProviderExtendedConfig, "filePathForKey"),
			FilePathForCrt:               xmaps.GetString(options.ProviderExtendedConfig, "filePathForCrt"),
			FilePathForCrtOnlyServer:     xmaps.GetString(options.ProviderExtendedConfig, "filePathForCrtOnlyServer"),
			FilePathForCrtOnlyIntermedia: xmaps.GetString(options.ProviderExtendedConfig, "filePathForCrtOnlyIntermedia"),
			PfxPassword:                  xmaps.GetString(options.ProviderExtendedConfig, "pfxPassword"),
			PfxEncoder:                   xmaps.GetString(options.ProviderExtendedConfig, "pfxEncoder"),
			JksAlias:                     xmaps.GetString(options.ProviderExtendedConfig, "jksAlias"),
			JksKeypass:                   xmaps.GetString(options.ProviderExtendedConfig, "jksKeypass"),
			JksStorepass:                 xmaps.GetString(options.ProviderExtendedConfig, "jksStorepass"),
		})
		return provider, err
	})
}
