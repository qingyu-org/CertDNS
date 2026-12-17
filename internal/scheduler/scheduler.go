package scheduler

import (
	"log/slog"

	"qingyu-certdns/internal/app"
	"qingyu-certdns/internal/certificate"
	"qingyu-certdns/internal/dns"
	"qingyu-certdns/internal/repository"
	"qingyu-certdns/internal/workflow"
)

func Setup() {
	workflowRepo := repository.NewWorkflowRepository()
	workflowRunRepo := repository.NewWorkflowRunRepository()
	acmeAccountRepo := repository.NewACMEAccountRepository()
	certificateRepo := repository.NewCertificateRepository()

	workflowSvc := workflow.NewWorkflowService(workflowRepo, workflowRunRepo)
	certificateSvc := certificate.NewCertificateService(acmeAccountRepo, certificateRepo)

	if err := initWorkflowScheduler(workflowSvc); err != nil {
		app.GetLogger().Error("failed to init workflow scheduler", slog.Any("error", err))
	}

	if err := initCertificateScheduler(certificateSvc); err != nil {
		app.GetLogger().Error("failed to init certificate scheduler", slog.Any("error", err))
	}

	dnsSvc := dns.NewDnsService(dns.NewDnsRepository(), repository.NewAccessRepository())
	if err := initDnsScheduler(dnsSvc); err != nil {
		app.GetLogger().Error("failed to init dns scheduler", slog.Any("error", err))
	}
}
