package notify

import (
	"context"
	"fmt"

	"qingyu-certdns/internal/app"
	"qingyu-certdns/internal/domain/dtos"
)

// Send sends a notification through the shared notify client.
func Send(ctx context.Context, req *SendNotificationRequest) error {
	_, err := NewClient().SendNotification(ctx, req)
	return err
}

type NotifyService struct {
	accessRepo accessRepository
}

func NewNotifyService(accessRepo accessRepository) *NotifyService {
	return &NotifyService{
		accessRepo: accessRepo,
	}
}

func (n *NotifyService) TestPush(ctx context.Context, req *dtos.NotifyTestPushReq) (*dtos.NotifyTestPushResp, error) {
	accessConfig := make(map[string]any)
	if access, err := n.accessRepo.GetById(ctx, req.AccessId); err != nil {
		return nil, fmt.Errorf("failed to get access #%s record: %w", req.AccessId, err)
	} else {
		if access.Reserve != "notif" {
			return nil, fmt.Errorf("access #%s is not available for notification", req.AccessId)
		}

		accessConfig = access.Config
	}

	notifyReq := &SendNotificationRequest{
		Provider:               req.Provider,
		ProviderAccessConfig:   accessConfig,
		ProviderExtendedConfig: make(map[string]any),
		Subject:                fmt.Sprintf("[%s] Notification Testing", app.AppName),
		Message:                fmt.Sprintf("Welcome to use %s!", app.AppName),
	}
	if err := Send(ctx, notifyReq); err != nil {
		return nil, err
	}

	return &dtos.NotifyTestPushResp{}, nil
}
