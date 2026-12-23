package bitiful

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	bitifulsdk "qingyu-certdns/pkg/sdk3rd/bitiful"
)

type fakeBitifulClient struct {
	req *bitifulsdk.UpdateCertRequest
}

func (f *fakeBitifulClient) UpdateCertWithContext(_ context.Context, req *bitifulsdk.UpdateCertRequest) (*bitifulsdk.UpdateCertResponse, error) {
	f.req = req
	return &bitifulsdk.UpdateCertResponse{}, nil
}

func TestDeployToCertificateDoesNotLogPrivateKey(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	client := &fakeBitifulClient{}
	deployer := &Deployer{
		config: &DeployerConfig{
			DeployTarget:    DEPLOY_TARGET_CERTIFICATE,
			CertificateName: "example-cert",
		},
		logger:    logger,
		sdkClient: client,
	}

	const certPEM = "-----BEGIN CERTIFICATE-----\nSECRET-CERT-CONTENT\n-----END CERTIFICATE-----"
	const keyPEM = "SECRET-PRIVATE-KEY-MATERIAL"
	if err := deployer.deployToCertificate(context.Background(), certPEM, keyPEM); err != nil {
		t.Fatalf("deployToCertificate() error = %v", err)
	}
	if client.req == nil || client.req.CertPrivateKey == nil || *client.req.CertPrivateKey != keyPEM {
		t.Fatalf("request did not include the private key")
	}

	output := logs.String()
	for _, secret := range []string{"SECRET-PRIVATE-KEY-MATERIAL", "SECRET-CERT-CONTENT", "cert_private_key", "cert_content"} {
		if strings.Contains(output, secret) {
			t.Fatalf("debug log leaked %q: %s", secret, output)
		}
	}
	if !strings.Contains(output, "example-cert") {
		t.Fatalf("debug log should include the certificate name: %s", output)
	}
}
