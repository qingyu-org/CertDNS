package notify

import (
	"context"

	"qingyu-certdns/internal/domain"
)

type accessRepository interface {
	GetById(ctx context.Context, id string) (*domain.Access, error)
}
