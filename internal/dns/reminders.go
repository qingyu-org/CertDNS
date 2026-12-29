package dns

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"qingyu-certdns/internal/app"
	"qingyu-certdns/internal/domain"
	"qingyu-certdns/internal/notify"
)

// Settings returns the global DNS management settings.
func (s *DnsService) Settings(ctx context.Context) (*DnsSettings, error) {
	return s.repo.GetSettings(ctx)
}

// UpdateSettings validates and persists global DNS management settings.
func (s *DnsService) UpdateSettings(ctx context.Context, actor Actor, req UpdateSettingsRequest) (*DnsSettings, error) {
	settings, err := s.repo.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	details := []string{}
	if req.ReminderEnabled != nil {
		settings.ReminderEnabled = *req.ReminderEnabled
		details = append(details, "到期提醒："+boolLabel(*req.ReminderEnabled, "开启", "关闭"))
	}
	if req.ThresholdDays != nil {
		seen := map[int]bool{}
		thresholds := []int{}
		for _, d := range *req.ThresholdDays {
			if d < 0 || d > 365 {
				return nil, InvalidField("thresholdDays", "提醒天数需在 0-365 之间")
			}
			if seen[d] {
				continue
			}
			seen[d] = true
			thresholds = append(thresholds, d)
		}
		if len(thresholds) == 0 {
			return nil, InvalidField("thresholdDays", "至少保留一个提醒阈值")
		}
		if len(thresholds) > 12 {
			return nil, InvalidField("thresholdDays", "提醒阈值最多设置 12 个")
		}
		sort.Sort(sort.Reverse(sort.IntSlice(thresholds)))
		settings.ThresholdDays = thresholds
		parts := make([]string, 0, len(thresholds))
		for _, d := range thresholds {
			parts = append(parts, strconv.Itoa(d))
		}
		details = append(details, "提醒阈值："+strings.Join(parts, "/")+" 天")
	}
	if req.NotificationAccessIDs != nil {
		accesses, err := s.accessRepository.ListActive(ctx)
		if err != nil {
			return nil, err
		}
		valid := map[string]bool{}
		for _, a := range accesses {
			if a.Reserve == "notif" {
				valid[a.Id] = true
			}
		}
		seen := map[string]bool{}
		ids := []string{}
		for _, id := range *req.NotificationAccessIDs {
			id = strings.TrimSpace(id)
			if id == "" || seen[id] {
				continue
			}
			if !valid[id] {
				return nil, InvalidField("notificationAccessIds", "包含无效或非通知用途的授权账户")
			}
			seen[id] = true
			ids = append(ids, id)
		}
		settings.NotificationAccessIDs = ids
		details = append(details, fmt.Sprintf("通知渠道：%d 个", len(ids)))
	}
	settings.Version++
	now := s.now()
	if err := s.repo.SaveSettings(ctx, settings, now); err != nil {
		return nil, err
	}
	if len(details) > 0 {
		s.recordAudit(ctx, &actor, DnsAuditLog{Action: "settings.update", Result: "success", Detail: strings.Join(details, "；"), OccurredAt: now})
	}
	return settings, nil
}

// RunReminders sends due expiry reminders through the configured notification channels.
func (s *DnsService) RunReminders(ctx context.Context) (*ReminderRunResult, error) {
	settings, err := s.repo.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	result := &ReminderRunResult{}
	if !settings.ReminderEnabled || len(settings.NotificationAccessIDs) == 0 {
		result.Finished = dbFormatTime(s.now())
		return result, nil
	}
	zones, err := s.repo.ListZones(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	accesses := s.accessMap(ctx)
	systemActor := Actor{Type: "system", ID: "scheduler", Label: "系统定时任务"}
	for i := range zones {
		zone := zones[i]
		if !zone.ReminderEnabled || zone.Registration.ExpiresAt == nil {
			continue
		}
		result.Checked++
		event, threshold, ok := reminderEvent(&zone, settings.ThresholdDays, now)
		if !ok {
			continue
		}
		expiresDate := zone.Registration.ExpiresAt.UTC().Format("2006-01-02")
		accessMissing := false
		for _, accessID := range settings.NotificationAccessIDs {
			access, ok := accesses[accessID]
			if !ok || access.Reserve != "notif" {
				accessMissing = true
				continue
			}
			dedupeKey := strings.Join([]string{zone.ID, event, strconv.Itoa(threshold), expiresDate, accessID}, "|")
			exists, err := s.repo.HasNotification(ctx, dedupeKey)
			if err != nil {
				return nil, err
			}
			if exists {
				result.Skipped++
				continue
			}
			subject, message := buildReminderMessage(&zone, event, threshold, now)
			sendErr := s.sendNotify(ctx, &notify.SendNotificationRequest{
				Provider:               domain.NotificationProviderType(access.Provider),
				ProviderAccessConfig:   access.Config,
				ProviderExtendedConfig: map[string]any{},
				Subject:                subject,
				Message:                message,
			})
			if sendErr != nil {
				result.Failed++
				s.recordAudit(ctx, &systemActor, DnsAuditLog{
					Action: "reminder.send", AccountID: zone.AccessID, ZoneID: zone.ID, ZoneName: zone.Name,
					Source: "schedule", Result: "failure", ErrorKey: "DNS_NOTIFY_FAILED",
					ErrorMessage: TruncateValue(sendErr.Error(), 260),
					Detail:       fmt.Sprintf("到期提醒发送失败（渠道 %s）", access.Name),
				})
				continue
			}
			if err := s.repo.InsertNotification(ctx, NewDnsID("dnn"), zone.ID, event, threshold, dedupeKey, access.Provider, "success", "", now); err != nil {
				app.GetLogger().Warn("failed to record dns reminder", "error", err)
			}
			result.Sent++
			s.recordAudit(ctx, &systemActor, DnsAuditLog{
				Action: "reminder.send", AccountID: zone.AccessID, ZoneID: zone.ID, ZoneName: zone.Name,
				Source: "schedule", Result: "success",
				Detail: fmt.Sprintf("已发送到期提醒（%s，渠道 %s）", reminderEventLabel(event, threshold), access.Name),
			})
		}
		if accessMissing {
			result.Skipped++
		}
	}
	result.Finished = dbFormatTime(now)
	return result, nil
}

func reminderEventLabel(event string, threshold int) string {
	if event == "expired" {
		return "域名已过期"
	}
	return fmt.Sprintf("剩余 %d 天阈值", threshold)
}

func buildReminderMessage(zone *DnsZone, event string, threshold int, now time.Time) (string, string) {
	expires := zone.Registration.ExpiresAt.UTC()
	days := int(expires.Sub(now).Hours() / 24)
	statusLine := fmt.Sprintf("剩余约 %d 天（提醒阈值 %d 天）", days, threshold)
	subject := fmt.Sprintf("[%s] 域名到期提醒：%s（剩余 %d 天）", app.AppName, zone.Name, days)
	if event == "expired" {
		statusLine = "域名已过期"
		subject = fmt.Sprintf("[%s] 域名已过期：%s", app.AppName, zone.Name)
	}
	lines := []string{
		"您好，以下域名即将到期或已经过期：",
		"",
		"域名：" + zone.Name,
		"解析服务商：" + providerDisplayName(zone.ProviderKey),
		"到期时间：" + expires.Format("2006-01-02 15:04 UTC"),
		"当前状态：" + statusLine,
		fmt.Sprintf("当前解析记录：%d 条", zone.RecordCount),
		"",
		"请及时续费域名，避免域名解析与 SSL 证书签发受到影响。",
		"登录 " + app.AppName + " 可查看该域名的解析记录与关联证书。",
	}
	return subject, strings.Join(lines, "\n")
}

// RunRDAPRefresh refreshes registration dates for zones with missing or stale
// registration data. RDAP is tried first with a WHOIS fallback.
func (s *DnsService) RunRDAPRefresh(ctx context.Context) (checked, updated, failed int) {
	s.rdapRefreshMu.Lock()
	defer s.rdapRefreshMu.Unlock()
	zones, err := s.repo.ListZones(ctx)
	if err != nil {
		return 0, 0, 0
	}
	now := s.now()
	actor := Actor{Type: "system", ID: "scheduler", Label: "系统定时任务"}
	for i := range zones {
		zone := zones[i]
		if zone.Registration.Locked || zone.Registration.Source == "manual" {
			continue
		}
		if zone.Registration.ExpiresAt != nil && zone.Registration.CheckedAt != nil && now.Sub(*zone.Registration.CheckedAt) < 7*24*time.Hour {
			continue
		}
		if checked >= 100 {
			break
		}
		checked++
		info, err := s.fetchRegistration(ctx, zone.Name)
		if err != nil || info == nil {
			failed++
			continue
		}
		ts := now
		canMerge := canMergeRegistrationDates(*info, zone.Registration)
		merged := mergeRegistrationInfo(*info, zone.Registration)
		merged.CheckedAt = &ts
		merged.Locked = false
		changed := !timePtrEqual(zone.Registration.RegisteredAt, merged.RegisteredAt) || !timePtrEqual(zone.Registration.ExpiresAt, merged.ExpiresAt)
		saved, err := s.repo.UpdateZoneRegistration(ctx, zone.ID, ZoneRegistrationUpdate{
			Registration:   merged,
			UpdatedAt:      now,
			PreserveManual: true,
			ReplaceDates:   !canMerge,
		})
		if err != nil {
			failed++
			continue
		}
		if !saved {
			continue
		}
		updated++
		if changed {
			s.recordAudit(ctx, &actor, DnsAuditLog{
				Action: "zone.rdap_refresh", AccountID: zone.AccessID, ZoneID: zone.ID, ZoneName: zone.Name,
				Source: "schedule", Result: "success", Detail: "通过 RDAP / WHOIS 更新域名注册信息",
			})
		}
	}
	return checked, updated, failed
}

// RunScheduledSync refreshes snapshots for all managed zones. It shares the
// maintenance lock so a scheduled sweep never overlaps the daily maintenance
// pipeline; when maintenance is running the sweep is skipped.
func (s *DnsService) RunScheduledSync(ctx context.Context) (synced, failed int) {
	if !maintenanceMu.TryLock() {
		return 0, 0
	}
	defer maintenanceMu.Unlock()
	return s.RunScheduledSyncLocked(ctx)
}

// RunScheduledSyncLocked refreshes snapshots for all managed zones while the
// caller already holds maintenanceMu.
func (s *DnsService) RunScheduledSyncLocked(ctx context.Context) (synced, failed int) {
	zones, err := s.repo.ListZones(ctx)
	if err != nil {
		return 0, 0
	}
	actor := Actor{Type: "system", ID: "scheduler", Label: "系统定时任务"}
	for i := range zones {
		zone := zones[i]
		if _, err := s.syncZoneInternal(ctx, actor, &zone, "schedule"); err != nil {
			failed++
			continue
		}
		synced++
	}
	return synced, failed
}

// RunScheduledRetry retries only zones whose last failure was caused by a
// transient provider/network error. It shares the maintenance lock with the
// full sweep so both jobs never run concurrently.
func (s *DnsService) RunScheduledRetry(ctx context.Context) (synced, failed int) {
	if !maintenanceMu.TryLock() {
		return 0, 0
	}
	defer maintenanceMu.Unlock()
	return s.RunScheduledRetryLocked(ctx)
}

// RunScheduledRetryLocked retries transient sync failures while the caller
// already holds maintenanceMu.
func (s *DnsService) RunScheduledRetryLocked(ctx context.Context) (synced, failed int) {
	zones, err := s.repo.ListZones(ctx)
	if err != nil {
		return 0, 0
	}
	actor := Actor{Type: "system", ID: "scheduler", Label: "系统定时任务"}
	for i := range zones {
		zone := zones[i]
		if !shouldAutoRetryZone(&zone) {
			continue
		}
		if _, err := s.syncZoneInternal(ctx, actor, &zone, "schedule"); err != nil {
			failed++
			continue
		}
		synced++
	}
	return synced, failed
}

var maintenanceMu sync.Mutex

// RunMaintenance executes the daily maintenance pipeline (RDAP refresh, zone sync, reminders).
func (s *DnsService) RunMaintenance(ctx context.Context) (*MaintenanceResult, error) {
	if !maintenanceMu.TryLock() {
		return nil, Conflict("DNS_MAINTENANCE_RUNNING", "维护任务正在运行，请稍后再试")
	}
	defer maintenanceMu.Unlock()
	res := &MaintenanceResult{}
	res.RDAPChecked, res.RDAPUpdated, res.RDAPFailed = s.RunRDAPRefresh(ctx)
	res.SyncZones, res.SyncFailed = s.RunScheduledSyncLocked(ctx)
	reminders, err := s.RunReminders(ctx)
	if err != nil {
		return res, err
	}
	res.Reminders = *reminders
	res.FinishedAt = s.now()
	return res, nil
}

// InitSchedule registers DNS management background jobs.
func (s *DnsService) InitSchedule(ctx context.Context) error {
	cron := app.GetScheduler()
	cron.MustAdd("dnsManageDailyMaintenance", "10 0 * * *", func() {
		runCtx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if _, err := s.RunMaintenance(runCtx); err != nil && !errors.Is(err, context.Canceled) {
			app.GetLogger().Warn("dns maintenance run failed", "error", err)
		}
	})
	cron.MustAdd("dnsManageZoneSync", "20 * * * *", func() {
		runCtx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		s.RunScheduledSync(runCtx)
	})
	cron.MustAdd("dnsManageZoneRetry", "*/10 * * * *", func() {
		runCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		s.RunScheduledRetry(runCtx)
	})
	// Populate missing registration dates immediately after startup instead of
	// waiting for the daily maintenance window.
	go s.refreshRegistrationsOnStartup()
	return nil
}

func (s *DnsService) refreshRegistrationsOnStartup() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	checked, updated, failed := s.RunRDAPRefresh(ctx)
	if checked > 0 {
		app.GetLogger().Info("dns registration refresh on startup",
			"checked", checked, "updated", updated, "failed", failed)
	}
}
