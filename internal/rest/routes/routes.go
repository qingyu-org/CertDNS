package routes

import (
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"

	"qingyu-certdns/internal/certificate"
	"qingyu-certdns/internal/dns"
	"qingyu-certdns/internal/notify"
	"qingyu-certdns/internal/repository"
	"qingyu-certdns/internal/rest/handlers"
	"qingyu-certdns/internal/statistics"
	"qingyu-certdns/internal/workflow"
)

var (
	certificateSvc *certificate.CertificateService
	workflowSvc    *workflow.WorkflowService
	statisticsSvc  *statistics.StatisticsService
	notifySvc      *notify.NotifyService
	dnsSvc         *dns.DnsService
)

func BindRouter(router *router.Router[*core.RequestEvent]) {
	accessRepo := repository.NewAccessRepository()
	workflowRepo := repository.NewWorkflowRepository()
	workflowRunRepo := repository.NewWorkflowRunRepository()
	acmeAccountRepo := repository.NewACMEAccountRepository()
	certificateRepo := repository.NewCertificateRepository()
	statisticsRepo := repository.NewStatisticsRepository()

	certificateSvc = certificate.NewCertificateService(acmeAccountRepo, certificateRepo)
	workflowSvc = workflow.NewWorkflowService(workflowRepo, workflowRunRepo)
	statisticsSvc = statistics.NewStatisticsService(statisticsRepo)
	notifySvc = notify.NewNotifyService(accessRepo)
	dnsSvc = dns.NewDnsService(dns.NewDnsRepository(), accessRepo)

	group := router.Group("/api")
	group.Bind(apis.RequireSuperuserAuth())
	handlers.NewCertificatesHandler(group, certificateSvc)
	handlers.NewWorkflowsHandler(group, workflowSvc)
	handlers.NewStatisticsHandler(group, statisticsSvc)
	handlers.NewNotificationsHandler(group, notifySvc)
	dns.NewDnsHandler(group, dnsSvc)
}
