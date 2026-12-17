package certificate

import (
	"context"

	"github.com/pocketbase/dbx"

	"qingyu-certdns/internal/domain"
)

type acmeAccountRepository interface {
	GetByCAAndAcctUrl(ctx context.Context, ca string, acctUrl string) (*domain.ACMEAccount, error)
}

type certificateRepository interface {
	GetById(ctx context.Context, id string) (*domain.Certificate, error)
	Save(ctx context.Context, certificate *domain.Certificate) (*domain.Certificate, error)
	DeleteWithExprs(ctx context.Context, exprs ...dbx.Expression) (int, error)
}
