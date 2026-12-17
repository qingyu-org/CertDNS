package scheduler

import (
	"context"
)

type dnsService interface {
	InitSchedule(ctx context.Context) error
}

func initDnsScheduler(service dnsService) error {
	return service.InitSchedule(context.Background())
}
