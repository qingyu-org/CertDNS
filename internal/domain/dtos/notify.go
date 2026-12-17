package dtos

import (
	"qingyu-certdns/internal/domain"
)

type NotifyTestPushReq struct {
	Provider domain.NotificationProviderType `json:"provider"`
	AccessId string                          `json:"accessId"`
}

type NotifyTestPushResp struct{}
