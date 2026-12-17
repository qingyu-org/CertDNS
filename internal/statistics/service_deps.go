package statistics

import (
	"context"

	"qingyu-certdns/internal/domain"
)

type statisticsRepository interface {
	Get(ctx context.Context) (*domain.Statistics, error)
}
