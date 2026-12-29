package dns

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"qingyu-certdns/internal/app"
	"qingyu-certdns/internal/domain"
	"qingyu-certdns/internal/notify"
	"qingyu-certdns/internal/repository"
)

type accessRepository interface {
	GetById(ctx context.Context, id string) (*domain.Access, error)
	ListActive(ctx context.Context) ([]*domain.Access, error)
}

type certificateRepository interface {
	ListMetadata(ctx context.Context) ([]*domain.Certificate, error)
}

// DnsService orchestrates DNS management, snapshot syncing, audit logging and reminders.
type DnsService struct {
	repo                  *DnsRepository
	accessRepository      accessRepository
	certificateRepository certificateRepository
	now                   func() time.Time
	newProvider           func(providerKey string, config map[string]any) (Provider, error)
	fetchRegistration     func(ctx context.Context, zoneName string) (*RegistrationInfo, error)
	sendNotify            func(ctx context.Context, req *notify.SendNotificationRequest) error
	syncLocks             sync.Map // zoneId -> *sync.Mutex
	rdapRefreshMu         sync.Mutex
	retryAttempts         int
	retryBaseDelay        time.Duration
	retrySleep            func(context.Context, time.Duration) error
}

// NewDnsService creates a DNS management service backed by SQLite.
func NewDnsService(repo *DnsRepository, accessRepo accessRepository) *DnsService {
	if repo == nil {
		repo = NewDnsRepository()
	}
	if accessRepo == nil {
		accessRepo = repository.NewAccessRepository()
	}
	return &DnsService{
		repo:                  repo,
		accessRepository:      accessRepo,
		certificateRepository: repository.NewCertificateRepository(),
		now:                   func() time.Time { return time.Now().UTC() },
		newProvider:           NewProvider,
		fetchRegistration:     fetchRegistration,
		sendNotify:            notify.Send,
	}
}

func providerDisplayName(providerKey string) string {
	if def, ok := GetProviderDefinition(providerKey); ok && def.DisplayName != "" {
		return def.DisplayName
	}
	return providerKey
}

func (s *DnsService) getAccess(ctx context.Context, accessID string) (*domain.Access, error) {
	if strings.TrimSpace(accessID) == "" {
		return nil, InvalidField("accessId", "请选择授权账户")
	}
	access, err := s.accessRepository.GetById(ctx, accessID)
	if err != nil {
		if errors.Is(err, domain.ErrRecordNotFound) {
			return nil, NotFound("授权账户不存在或已删除")
		}
		return nil, err
	}
	return access, nil
}

func (s *DnsService) providerFor(access *domain.Access) (Provider, ProviderCapabilities, error) {
	if access == nil {
		return nil, ProviderCapabilities{}, NotFound("授权账户不存在或已删除")
	}
	if access.Reserve == "notif" || access.Reserve == "ca" {
		return nil, ProviderCapabilities{}, Unsupported("该授权账户用于通知或证书服务，不支持纳管 DNS 解析")
	}
	def, ok := GetProviderDefinition(access.Provider)
	if !ok {
		return nil, ProviderCapabilities{}, Unsupported(fmt.Sprintf("服务商 %s 暂不支持 DNS 解析管理", access.Provider))
	}
	provider, err := s.newProvider(access.Provider, access.Config)
	if err != nil {
		return nil, ProviderCapabilities{}, err
	}
	return provider, cloneCapabilities(def.Capabilities), nil
}

// applyZoneTTLPolicy merges provider-reported TTL limits into a copy of the
// static capabilities and keeps the TTL range internally consistent.
func applyZoneTTLPolicy(caps ProviderCapabilities, policy ZoneTTLPolicy) ProviderCapabilities {
	if policy.MinTTL > 0 {
		caps.MinTTL = policy.MinTTL
	}
	if policy.MaxTTL > 0 {
		caps.MaxTTL = policy.MaxTTL
	}
	if policy.DefaultTTL > 0 {
		caps.DefaultTTL = policy.DefaultTTL
	}
	if caps.MinTTL <= 0 {
		caps.MinTTL = 1
	}
	if caps.MaxTTL < caps.MinTTL {
		caps.MaxTTL = caps.MinTTL
	}
	if !(caps.SupportsAutoTTL && caps.DefaultTTL == 1) {
		if caps.DefaultTTL < caps.MinTTL {
			caps.DefaultTTL = caps.MinTTL
		} else if caps.DefaultTTL > caps.MaxTTL {
			caps.DefaultTTL = caps.MaxTTL
		}
	}
	return caps
}

// resolveZoneCapabilities queries the provider's optional live TTL policy for
// the zone and falls back to the static provider capabilities on failure.
func resolveZoneCapabilities(ctx context.Context, provider Provider, zone RemoteZoneRef, caps ProviderCapabilities) ProviderCapabilities {
	resolved := cloneCapabilities(caps)
	resolver, ok := provider.(ZoneTTLPolicyProvider)
	if !ok || resolver == nil {
		return resolved
	}
	policy, err := resolver.ZoneTTLPolicy(ctx, zone)
	if err != nil {
		return resolved
	}
	return applyZoneTTLPolicy(resolved, policy)
}

func (s *DnsService) accessMap(ctx context.Context) map[string]*domain.Access {
	out := map[string]*domain.Access{}
	accesses, err := s.accessRepository.ListActive(ctx)
	if err != nil {
		return out
	}
	for _, a := range accesses {
		out[a.Id] = a
	}
	return out
}

func (s *DnsService) enrichZone(z *DnsZone, accesses map[string]*domain.Access) {
	if z == nil {
		return
	}
	z.ProviderName = providerDisplayName(z.ProviderKey)
	z.State = effectiveZoneSyncState(z.State, z.LastErrorKey)
	z.ExpiryState = ExpiryUnknown
	if access, ok := accesses[z.AccessID]; ok {
		z.AccessName = access.Name
		z.AccessProvider = access.Provider
		z.AccessDeleted = false
	} else {
		z.AccessName = ""
		z.AccessProvider = ""
		z.AccessDeleted = true
	}
	applyExpiryInfoAt(z, s.now())
}

// Providers returns capabilities of all DNS management providers.
func (s *DnsService) Providers() []ProviderCapabilities {
	return ListProviderCapabilities()
}

// ListAccounts returns eligible access records enriched with DNS management statistics.
func (s *DnsService) ListAccounts(ctx context.Context) ([]DnsAccount, error) {
	accesses, err := s.accessRepository.ListActive(ctx)
	if err != nil {
		return nil, err
	}
	accounts, err := s.repo.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	accountByAccess := map[string]DnsAccount{}
	for _, a := range accounts {
		accountByAccess[a.AccessID] = a
	}
	zones, err := s.repo.ListZones(ctx)
	if err != nil {
		return nil, err
	}
	zoneCount := map[string]int{}
	for _, z := range zones {
		zoneCount[z.AccessID]++
	}
	out := []DnsAccount{}
	for _, access := range accesses {
		def, ok := GetProviderDefinition(access.Provider)
		if !ok || access.Reserve != "" {
			continue
		}
		item := DnsAccount{
			AccessID:         access.Id,
			AccessName:       access.Name,
			AccessProvider:   access.Provider,
			ProviderKey:      def.ProviderKey,
			ProviderName:     def.DisplayName,
			Enabled:          true,
			AccessConfigured: len(access.Config) > 0,
		}
		if stored, ok := accountByAccess[access.Id]; ok {
			item.ID = stored.ID
			item.Enabled = stored.Enabled
			item.LastDiscoveryAt = stored.LastDiscoveryAt
			item.LastSyncAt = stored.LastSyncAt
			item.LastErrorKey = stored.LastErrorKey
		}
		item.ManagedZoneCount = zoneCount[access.Id]
		if item.ProviderName == "" {
			item.ProviderName = access.Provider
		}
		caps := cloneCapabilities(def.Capabilities)
		item.Capabilities = &caps
		if item.ID == "" {
			item.CreatedAt = access.CreatedAt
			item.UpdatedAt = access.UpdatedAt
		}
		out = append(out, item)
	}
	return out, nil
}

// NotificationAccounts lists access records reserved for notifications.
func (s *DnsService) NotificationAccounts(ctx context.Context) ([]NotificationAccount, error) {
	accesses, err := s.accessRepository.ListActive(ctx)
	if err != nil {
		return nil, err
	}
	out := []NotificationAccount{}
	for _, access := range accesses {
		if access.Reserve != "notif" {
			continue
		}
		out = append(out, NotificationAccount{ID: access.Id, Name: access.Name, Provider: access.Provider})
	}
	return out, nil
}

// Discover fetches remote zones available in a provider access.
func (s *DnsService) Discover(ctx context.Context, accessID string) (*DiscoveryResult, error) {
	access, err := s.getAccess(ctx, accessID)
	if err != nil {
		return nil, err
	}
	provider, _, err := s.providerFor(access)
	if err != nil {
		return nil, err
	}
	now := s.now()
	zones, err := provider.ListZones(ctx)
	if err != nil {
		acc, accErr := s.repo.EnsureAccount(ctx, accessID, now)
		if accErr == nil {
			_ = s.repo.TouchAccountDiscovery(ctx, acc.AccessID, now, toAPIError(err).Key)
		}
		return nil, err
	}
	acc, err := s.repo.EnsureAccount(ctx, accessID, now)
	if err == nil {
		_ = s.repo.TouchAccountDiscovery(ctx, acc.AccessID, now, "")
	}
	managed := map[string]DnsZone{}
	if acc != nil {
		if zs, e := s.repo.ListZonesByAccount(ctx, acc.ID); e == nil {
			for _, z := range zs {
				managed[z.ExternalID] = z
			}
		}
	}
	seen := map[string]bool{}
	result := &DiscoveryResult{
		AccessID:     access.Id,
		ProviderKey:  providerDisplayForAccess(access),
		ProviderName: providerDisplayName(providerDisplayForAccess(access)),
		Zones:        []DiscoveryZone{},
		FetchedAt:    now,
	}
	for _, rz := range zones {
		extID := strings.TrimSpace(rz.ExternalID)
		name := NormalizeZoneName(rz.Name)
		if extID == "" || name == "" || seen[extID] {
			continue
		}
		seen[extID] = true
		dz := DiscoveryZone{
			ExternalID:  extID,
			Name:        name,
			Nameservers: append([]string{}, rz.Nameservers...),
			RecordCount: rz.RecordCount,
		}
		if mz, ok := managed[extID]; ok {
			dz.Managed = true
			dz.ZoneID = mz.ID
			dz.State = mz.State
		}
		result.Zones = append(result.Zones, dz)
	}
	sort.Slice(result.Zones, func(i, j int) bool { return result.Zones[i].Name < result.Zones[j].Name })
	return result, nil
}

func providerDisplayForAccess(access *domain.Access) string {
	if def, ok := GetProviderDefinition(access.Provider); ok {
		return def.ProviderKey
	}
	return access.Provider
}

// ManageZones adds selected remote zones to DNS management and performs an initial sync.
func (s *DnsService) ManageZones(ctx context.Context, actor Actor, req ManageZonesRequest) (*ZoneBatchResult, error) {
	if len(req.Zones) == 0 {
		return nil, InvalidField("zones", "请至少选择一个要纳管的域名")
	}
	if len(req.Zones) > 500 {
		return nil, InvalidField("zones", "单次最多纳管 500 个域名")
	}
	access, err := s.getAccess(ctx, req.AccessID)
	if err != nil {
		return nil, err
	}
	provider, _, err := s.providerFor(access)
	if err != nil {
		return nil, err
	}
	now := s.now()
	acc, err := s.repo.EnsureAccount(ctx, access.Id, now)
	if err != nil {
		return nil, err
	}
	remoteZones, err := provider.ListZones(ctx)
	if err != nil {
		_ = s.repo.TouchAccountDiscovery(ctx, access.Id, now, toAPIError(err).Key)
		return nil, err
	}
	_ = s.repo.TouchAccountDiscovery(ctx, access.Id, now, "")
	byExternal := map[string]RemoteZone{}
	byName := map[string]RemoteZone{}
	for _, rz := range remoteZones {
		ext := strings.TrimSpace(rz.ExternalID)
		name := NormalizeZoneName(rz.Name)
		if ext != "" {
			byExternal[ext] = rz
		}
		if name != "" {
			byName[name] = rz
		}
	}
	result := &ZoneBatchResult{Operation: "manage", Items: []ZoneBatchItemResult{}}
	managedZones := make([]*DnsZone, 0, len(req.Zones))
	seen := map[string]bool{}
	for _, ref := range req.Zones {
		refName := NormalizeZoneName(ref.Name)
		ext := strings.TrimSpace(ref.ExternalID)
		if ext == "" && refName != "" {
			if rz, ok := byName[refName]; ok {
				ext = strings.TrimSpace(rz.ExternalID)
			}
		}
		if ext != "" && seen[ext] {
			continue
		}
		if ext != "" {
			seen[ext] = true
		}
		if ext == "" {
			result.Failed++
			result.Items = append(result.Items, ZoneBatchItemResult{Name: refName, ErrorKey: "DNS_ZONE_NOT_FOUND", Message: "未在服务商中找到该域名"})
			continue
		}
		rz, ok := byExternal[ext]
		if !ok {
			result.Failed++
			result.Items = append(result.Items, ZoneBatchItemResult{Name: refName, ErrorKey: "DNS_ZONE_NOT_FOUND", Message: "未在服务商中找到该域名"})
			continue
		}
		name := NormalizeZoneName(rz.Name)
		if existing, err := s.repo.GetZoneByAccountExternal(ctx, acc.ID, ext); err == nil && existing != nil {
			// Already managed; return success so retries are idempotent.
			result.Succeeded++
			result.Items = append(result.Items, ZoneBatchItemResult{ZoneID: existing.ID, Name: existing.Name, Success: true, Message: "该域名已在纳管列表中"})
			continue
		}
		zone := &DnsZone{
			ID:              NewDnsID("dnz"),
			AccountID:       acc.ID,
			AccessID:        access.Id,
			ProviderKey:     providerDisplayForAccess(access),
			ExternalID:      ext,
			Name:            name,
			State:           "active",
			Nameservers:     append([]string{}, rz.Nameservers...),
			RemoteCreatedAt: rz.RemoteCreatedAt,
			Registration: RegistrationInfo{
				Source: "unknown",
			},
			ReminderEnabled: true,
			ReminderDays:    0,
			ManagedAt:       now,
			Version:         1,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := s.repo.InsertZone(ctx, zone); err != nil {
			result.Failed++
			result.Items = append(result.Items, ZoneBatchItemResult{Name: name, ErrorKey: "DNS_INTERNAL_ERROR", Message: "保存纳管域名失败"})
			s.recordAudit(ctx, &actor, DnsAuditLog{Action: "zone.manage", AccountID: access.Id, ZoneID: zone.ID, ZoneName: name, Result: "failure", ErrorKey: "DNS_INTERNAL_ERROR", ErrorMessage: "保存纳管域名失败"})
			continue
		}
		result.Succeeded++
		result.Items = append(result.Items, ZoneBatchItemResult{ZoneID: zone.ID, Name: name, Success: true})
		s.recordAudit(ctx, &actor, DnsAuditLog{Action: "zone.manage", AccountID: access.Id, ZoneID: zone.ID, ZoneName: name, Result: "success", Detail: "纳管域名 " + name + "（" + providerDisplayName(providerDisplayForAccess(access)) + "）"})
		managedZones = append(managedZones, zone)
		// Best-effort initial sync; failures are reflected on the zone state.
		_, _ = s.syncZoneInternal(ctx, actor, zone, "web")
	}
	// Registration lookups do not block onboarding the rest of the batch and
	// are bounded in concurrency and total time.
	s.refreshManagedZoneRegistrations(ctx, &actor, managedZones)
	return result, nil
}

// refreshManagedZoneRegistrations refreshes newly managed zones with a small
// worker pool. The total wait is capped so a large batch or slow registry
// never holds the manage request indefinitely; remaining zones are picked up
// by the scheduled refresh job.
func (s *DnsService) refreshManagedZoneRegistrations(ctx context.Context, actor *Actor, zones []*DnsZone) {
	if len(zones) == 0 {
		return
	}
	refreshCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	workers := min(4, len(zones))
	jobs := make(chan *DnsZone)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for zone := range jobs {
				if refreshCtx.Err() != nil {
					continue
				}
				s.refreshManagedZoneRegistration(refreshCtx, actor, zone)
			}
		}()
	}
	for _, zone := range zones {
		select {
		case jobs <- zone:
		case <-refreshCtx.Done():
			break
		}
		if refreshCtx.Err() != nil {
			break
		}
	}
	close(jobs)
	wg.Wait()
}

// refreshManagedZoneRegistration fills registration and expiry dates for a
// newly managed zone. Failures are best-effort because the zone can still be
// refreshed manually or by the scheduled job.
func (s *DnsService) refreshManagedZoneRegistration(ctx context.Context, actor *Actor, zone *DnsZone) {
	if zone == nil || actor == nil {
		return
	}
	info, err := s.fetchRegistration(ctx, zone.Name)
	if err != nil || info == nil {
		return
	}
	now := s.now()
	canMerge := canMergeRegistrationDates(*info, zone.Registration)
	merged := mergeRegistrationInfo(*info, zone.Registration)
	merged.CheckedAt = &now
	merged.Locked = zone.Registration.Locked
	updated, err := s.repo.UpdateZoneRegistration(ctx, zone.ID, ZoneRegistrationUpdate{
		Registration:   merged,
		UpdatedAt:      now,
		PreserveManual: true,
		ReplaceDates:   !canMerge,
	})
	if err != nil || !updated {
		return
	}
	s.recordAudit(ctx, actor, DnsAuditLog{
		Action: "zone.rdap_refresh", AccountID: zone.AccessID, ZoneID: zone.ID, ZoneName: zone.Name,
		Source: "web", Result: "success", Detail: "纳管时获取域名注册信息",
	})
}

// UnmanageZones removes zones from local management without touching remote DNS data.
func (s *DnsService) UnmanageZones(ctx context.Context, actor Actor, zoneIDs []string) (*ZoneBatchResult, error) {
	if len(zoneIDs) == 0 {
		return nil, InvalidField("zoneIds", "请选择要取消纳管的域名")
	}
	result := &ZoneBatchResult{Operation: "unmanage", Items: []ZoneBatchItemResult{}}
	seen := map[string]bool{}
	for _, id := range zoneIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		zone, err := s.repo.GetZone(ctx, id)
		if err != nil {
			item := ZoneBatchItemResult{ZoneID: id, Success: false, ErrorKey: toAPIError(err).Key, Message: toAPIError(err).Message}
			result.Failed++
			result.Items = append(result.Items, item)
			continue
		}
		if err := s.repo.DeleteZone(ctx, zone.ID); err != nil {
			result.Failed++
			result.Items = append(result.Items, ZoneBatchItemResult{ZoneID: id, Name: zone.Name, ErrorKey: "DNS_INTERNAL_ERROR", Message: "取消纳管失败"})
			continue
		}
		result.Succeeded++
		result.Items = append(result.Items, ZoneBatchItemResult{ZoneID: id, Name: zone.Name, Success: true})
		s.recordAudit(ctx, &actor, DnsAuditLog{Action: "zone.unmanage", AccountID: zone.AccessID, ZoneID: zone.ID, ZoneName: zone.Name, Result: "success", Detail: "取消纳管域名 " + zone.Name})
	}
	return result, nil
}

// SyncZones refreshes local snapshots for the given zones.
func (s *DnsService) SyncZones(ctx context.Context, actor Actor, zoneIDs []string) (*ZoneBatchResult, error) {
	if len(zoneIDs) == 0 {
		return nil, InvalidField("zoneIds", "请选择要同步的域名")
	}
	result := &ZoneBatchResult{Operation: "sync", Items: []ZoneBatchItemResult{}}
	seen := map[string]bool{}
	for _, id := range zoneIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		zone, err := s.repo.GetZone(ctx, id)
		if err != nil {
			apiErr := toAPIError(err)
			result.Failed++
			result.Items = append(result.Items, ZoneBatchItemResult{ZoneID: id, ErrorKey: apiErr.Key, Message: apiErr.Message, Retryable: apiErr.Retryable})
			continue
		}
		if _, err := s.syncZoneInternal(ctx, actor, zone, "web"); err != nil {
			apiErr := toAPIError(err)
			result.Failed++
			result.Items = append(result.Items, ZoneBatchItemResult{ZoneID: zone.ID, Name: zone.Name, ErrorKey: apiErr.Key, Message: apiErr.Message, Retryable: apiErr.Retryable})
			continue
		}
		result.Succeeded++
		result.Items = append(result.Items, ZoneBatchItemResult{ZoneID: zone.ID, Name: zone.Name, Success: true})
	}
	return result, nil
}

// syncZoneInternal serializes snapshot refreshes per zone, reloads the latest
// zone state under the lock, then fetches remote records and atomically stores
// a fresh snapshot.
func (s *DnsService) syncZoneInternal(ctx context.Context, actor Actor, zone *DnsZone, source string) (*DnsZone, error) {
	if zone == nil {
		return nil, NotFound("纳管域名不存在")
	}
	mu := s.zoneSyncMutex(zone.ID)
	mu.Lock()
	defer mu.Unlock()
	fresh, err := s.repo.GetZone(ctx, zone.ID)
	if err != nil {
		return nil, err
	}
	return s.syncZoneLocked(ctx, actor, fresh, source)
}

func (s *DnsService) zoneSyncMutex(zoneID string) *sync.Mutex {
	value, _ := s.syncLocks.LoadOrStore(zoneID, &sync.Mutex{})
	mu, ok := value.(*sync.Mutex)
	if !ok {
		mu = &sync.Mutex{}
		s.syncLocks.Store(zoneID, mu)
	}
	return mu
}

// syncAfterMutation refreshes the snapshot after a remote write succeeded.
// Failures are reported as a warning instead of failing the request because
// the remote change is already effective.
func (s *DnsService) syncAfterMutation(ctx context.Context, actor Actor, zone *DnsZone, source string) *SyncWarning {
	if _, err := s.syncZoneInternal(ctx, actor, zone, source); err != nil {
		apiErr := toAPIError(err)
		if apiErr == nil {
			apiErr = &APIError{Key: "DNS_INTERNAL_ERROR", Message: "服务器内部错误"}
		}
		return &SyncWarning{Key: apiErr.Key, Message: apiErr.Message, Retryable: isTransientSyncError(err)}
	}
	return nil
}

func (s *DnsService) syncZoneLocked(ctx context.Context, actor Actor, zone *DnsZone, source string) (*DnsZone, error) {
	if zone == nil {
		return nil, NotFound("纳管域名不存在")
	}
	now := s.now()
	fail := func(err error) (*DnsZone, error) {
		apiErr := toAPIError(err)
		state := syncFailureState(err)
		persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = s.repo.UpdateZoneSyncFailure(persistCtx, zone.ID, state, apiErr.Key, now)
		detail := ""
		if state == "sync_warning" {
			detail = "临时错误，系统将自动重试"
		}
		s.recordAudit(persistCtx, &actor, DnsAuditLog{
			Action: "zone.sync", AccountID: zone.AccessID, ZoneID: zone.ID, ZoneName: zone.Name,
			Source: source, Result: "failure", ErrorKey: apiErr.Key, ErrorMessage: apiErr.Message, Detail: detail,
		})
		return nil, err
	}
	access, err := s.accessRepository.GetById(ctx, zone.AccessID)
	if err != nil {
		if !errors.Is(err, domain.ErrRecordNotFound) {
			return fail(err)
		}
		return fail(NotFound("授权账户不存在或已删除"))
	}
	remotes, caps, err := s.listZoneRecordsWithRetry(ctx, access, zone)
	if err != nil {
		return fail(err)
	}
	existing, err := s.repo.ListRecordsByZone(ctx, zone.ID)
	if err != nil {
		return fail(err)
	}
	existingByExt := make(map[string]DnsRecord, len(existing))
	for _, rec := range existing {
		existingByExt[rec.ExternalID] = rec
	}
	matchedOld := make(map[string]bool, len(existing))
	usedExt := map[string]bool{}
	lineNames := map[string]string{}
	for _, l := range caps.Lines {
		lineNames[l.ID] = l.Name
	}
	records := make([]DnsRecord, 0, len(remotes))
	added, updated, removed := 0, 0, 0
	for _, rr := range remotes {
		typ := strings.ToUpper(strings.TrimSpace(rr.Type))
		if typ == "" {
			continue
		}
		ext := strings.TrimSpace(rr.ExternalID)
		fp := RecordFingerprint(rr)
		if ext == "" || usedExt[ext] {
			base := "syn:" + fp[:16]
			ext = base
			for k := 1; usedExt[ext]; k++ {
				ext = fmt.Sprintf("%s#%d", base, k)
			}
		}
		usedExt[ext] = true
		name := strings.TrimSpace(rr.Name)
		if name == "" {
			name = RelativeRecordName(zone.Name, "")
		}
		rec := DnsRecord{
			ZoneID:         zone.ID,
			ExternalID:     ext,
			Name:           name,
			FQDN:           RecordFQDN(zone.Name, name),
			Type:           typ,
			Value:          rr.Value,
			TTL:            rr.TTL,
			Priority:       cloneIntPtr(rr.Priority),
			Weight:         cloneIntPtr(rr.Weight),
			Port:           cloneIntPtr(rr.Port),
			LineID:         rr.LineID,
			LineName:       rr.LineName,
			Enabled:        rr.Enabled,
			Proxied:        cloneBoolPtr(rr.Proxied),
			Proxiable:      rr.Proxiable || (caps.SupportsProxied && containsString(caps.ProxyTypes, typ)),
			Remark:         rr.Remark,
			ReadOnly:       rr.ReadOnly,
			ReadOnlyReason: rr.ReadOnlyReason,
			Fingerprint:    fp,
			ObservedAt:     now,
		}
		if rec.LineID == "" {
			rec.LineID = caps.DefaultLineID
		}
		rec.LineName = resolveLineName(rec.LineID, rec.LineName, lineNames)
		if prev, ok := existingByExt[ext]; ok {
			rec.ID = prev.ID
			rec.Version = prev.Version
			matchedOld[prev.ID] = true
			if prev.Fingerprint != fp {
				rec.Version++
				updated++
			}
		} else {
			rec.ID = NewDnsID("dnr")
			rec.Version = 1
			// Match an existing record with identical content but a changed external ID.
			adopted := false
			for _, prev := range existing {
				if prev.Fingerprint == fp && !matchedOld[prev.ID] {
					matchedOld[prev.ID] = true
					rec.ID = prev.ID
					rec.Version = prev.Version
					adopted = true
					break
				}
			}
			if !adopted {
				added++
			}
		}
		records = append(records, rec)
	}
	for _, prev := range existing {
		if !matchedOld[prev.ID] {
			removed++
		}
	}
	snapshotVersion := zone.SnapshotVersion + 1
	if err := s.repo.ReplaceZoneSnapshot(ctx, zone.ID, records, now, "active", "", snapshotVersion); err != nil {
		return fail(err)
	}
	detail := fmt.Sprintf("同步完成：共 %d 条记录（新增 %d，变更 %d，移除 %d）", len(records), added, updated, removed)
	s.recordAudit(ctx, &actor, DnsAuditLog{
		Action: "zone.sync", AccountID: zone.AccessID, ZoneID: zone.ID, ZoneName: zone.Name,
		Source: source, Result: "success", Detail: detail,
	})
	_ = s.repo.TouchAccountSync(ctx, zone.AccessID, now, "")
	updatedZone, err := s.repo.GetZone(ctx, zone.ID)
	if err != nil {
		return nil, err
	}
	s.enrichZone(updatedZone, s.accessMap(ctx))
	return updatedZone, nil
}

// ListZones returns a filtered, paginated, sorted list of managed zones.
func (s *DnsService) ListZones(ctx context.Context, filter ZoneListFilter) (*PageResult[DnsZone], error) {
	all, err := s.repo.ListZones(ctx)
	if err != nil {
		return nil, err
	}
	accesses := s.accessMap(ctx)
	items := make([]DnsZone, 0, len(all))
	for i := range all {
		z := all[i]
		s.enrichZone(&z, accesses)
		items = append(items, z)
	}
	kw := strings.ToLower(strings.TrimSpace(filter.Keyword))
	filtered := make([]DnsZone, 0, len(items))
	for _, z := range items {
		if filter.AccountID != "" && z.AccessID != filter.AccountID && z.AccountID != filter.AccountID {
			continue
		}
		if filter.ProviderKey != "" && z.ProviderKey != filter.ProviderKey {
			continue
		}
		if filter.State != "" {
			if filter.State == "sync_issue" {
				if z.State != "sync_error" && z.State != "sync_warning" {
					continue
				}
			} else if z.State != filter.State {
				continue
			}
		}
		if filter.Expiry != "" && z.ExpiryState != filter.Expiry {
			continue
		}
		if kw != "" {
			hay := strings.ToLower(z.Name + " " + z.Remark + " " + z.AccessName + " " + z.ProviderName)
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		filtered = append(filtered, z)
	}
	sortOrder := strings.ToLower(filter.SortOrder)
	if sortOrder != "asc" && sortOrder != "desc" {
		sortOrder = "asc"
	}
	desc := sortOrder == "desc"
	switch filter.SortBy {
	case "expiresAt":
		sort.SliceStable(filtered, func(i, j int) bool {
			a, b := filtered[i].Registration.ExpiresAt, filtered[j].Registration.ExpiresAt
			if a == nil && b == nil {
				return filtered[i].Name < filtered[j].Name
			}
			if a == nil {
				return !desc
			}
			if b == nil {
				return desc
			}
			if desc {
				return a.After(*b)
			}
			return a.Before(*b)
		})
	case "managedAt":
		sort.SliceStable(filtered, func(i, j int) bool {
			if desc {
				return filtered[i].ManagedAt.After(filtered[j].ManagedAt)
			}
			return filtered[i].ManagedAt.Before(filtered[j].ManagedAt)
		})
	case "recordCount":
		sort.SliceStable(filtered, func(i, j int) bool {
			if desc {
				return filtered[i].RecordCount > filtered[j].RecordCount
			}
			return filtered[i].RecordCount < filtered[j].RecordCount
		})
	case "updatedAt":
		sort.SliceStable(filtered, func(i, j int) bool {
			if desc {
				return filtered[i].UpdatedAt.After(filtered[j].UpdatedAt)
			}
			return filtered[i].UpdatedAt.Before(filtered[j].UpdatedAt)
		})
	case "lastSyncAt":
		sort.SliceStable(filtered, func(i, j int) bool {
			a, b := filtered[i].LastSyncAt, filtered[j].LastSyncAt
			if a == nil {
				return !desc
			}
			if b == nil {
				return desc
			}
			if desc {
				return a.After(*b)
			}
			return a.Before(*b)
		})
	default:
		sort.SliceStable(filtered, func(i, j int) bool {
			if desc {
				return filtered[i].Name > filtered[j].Name
			}
			return filtered[i].Name < filtered[j].Name
		})
	}
	page, perPage := normalizePagination(filter.Page, filter.PerPage, 20)
	itemsPage, total := paginate(filtered, page, perPage)
	return &PageResult[DnsZone]{Items: itemsPage, Page: page, PerPage: perPage, TotalItems: total, TotalPages: totalPages(total, perPage)}, nil
}

func normalizePagination(page, perPage, defaultPerPage int) (int, int) {
	if page < 1 {
		page = 1
	}
	if perPage <= 0 {
		perPage = defaultPerPage
	}
	if perPage > 200 {
		perPage = 200
	}
	return page, perPage
}

func totalPages(total, perPage int) int {
	if perPage <= 0 || total <= 0 {
		return 0
	}
	return (total + perPage - 1) / perPage
}

func paginate[T any](items []T, page, perPage int) ([]T, int) {
	total := len(items)
	start := (page - 1) * perPage
	if start >= total {
		return []T{}, total
	}
	end := start + perPage
	if end > total {
		end = total
	}
	out := make([]T, end-start)
	copy(out, items[start:end])
	return out, total
}

// GetZone returns a single enriched zone.
func (s *DnsService) GetZone(ctx context.Context, id string) (*DnsZone, error) {
	zone, err := s.repo.GetZone(ctx, id)
	if err != nil {
		return nil, err
	}
	s.enrichZone(zone, s.accessMap(ctx))
	return zone, nil
}

// UpdateZone updates metadata, reminder settings, or registration dates.
func (s *DnsService) UpdateZone(ctx context.Context, actor Actor, zoneID string, req UpdateZoneRequest) (*DnsZone, error) {
	zone, err := s.repo.GetZone(ctx, zoneID)
	if err != nil {
		return nil, err
	}
	if req.ExpectedVersion != nil && *req.ExpectedVersion != zone.Version {
		return nil, Conflict("DNS_ZONE_VERSION_CONFLICT", "域名信息已发生变化，请刷新后重试")
	}
	now := s.now()
	details := []string{}
	if req.ReminderEnabled != nil {
		if zone.ReminderEnabled != *req.ReminderEnabled {
			details = append(details, fmt.Sprintf("到期提醒：%s", boolLabel(*req.ReminderEnabled, "开启", "关闭")))
		}
		zone.ReminderEnabled = *req.ReminderEnabled
	}
	if req.ReminderDays != nil {
		if *req.ReminderDays < 0 || *req.ReminderDays > 3650 {
			return nil, InvalidField("reminderDays", "提前提醒天数需在 0-3650 之间")
		}
		if zone.ReminderDays != *req.ReminderDays {
			if *req.ReminderDays == 0 {
				details = append(details, "提前提醒天数：跟随全局设置")
			} else {
				details = append(details, fmt.Sprintf("提前提醒天数：%d 天", *req.ReminderDays))
			}
		}
		zone.ReminderDays = *req.ReminderDays
	}
	if req.Remark != nil {
		remark := strings.TrimSpace(*req.Remark)
		if len([]rune(remark)) > 255 {
			return nil, InvalidField("remark", "备注不能超过 255 个字符")
		}
		if zone.Remark != remark {
			details = append(details, "更新备注")
		}
		zone.Remark = remark
	}
	if req.Registration != nil {
		reg := req.Registration
		prevRegisteredAt := zone.Registration.RegisteredAt
		prevExpiresAt := zone.Registration.ExpiresAt
		prevSource := zone.Registration.Source
		if reg.Locked != nil {
			if zone.Registration.Locked != *reg.Locked {
				details = append(details, boolLabel(*reg.Locked, "锁定到期信息", "解锁到期信息"))
			}
			zone.Registration.Locked = *reg.Locked
		}
		if reg.Clear {
			if zone.Registration.Locked {
				return nil, InvalidField("registration", "到期信息已锁定，请先解锁后再修改")
			}
			hadInfo := zone.Registration.RegisteredAt != nil || zone.Registration.ExpiresAt != nil || zone.Registration.Source != "manual"
			zone.Registration.RegisteredAt = nil
			zone.Registration.ExpiresAt = nil
			zone.Registration.CheckedAt = nil
			zone.Registration.Source = "manual"
			if hadInfo {
				details = append(details, "清空到期信息")
			}
		} else if !zone.Registration.Locked {
			if reg.RegisteredAt != nil {
				if strings.TrimSpace(*reg.RegisteredAt) == "" {
					zone.Registration.RegisteredAt = nil
				} else {
					t, ok := parseTimeFlexible(*reg.RegisteredAt)
					if !ok {
						return nil, InvalidField("registration.registeredAt", "注册时间格式不正确")
					}
					ts := t
					zone.Registration.RegisteredAt = &ts
				}
			}
			if reg.ExpiresAt != nil {
				if strings.TrimSpace(*reg.ExpiresAt) == "" {
					zone.Registration.ExpiresAt = nil
				} else {
					t, ok := parseTimeFlexible(*reg.ExpiresAt)
					if !ok {
						return nil, InvalidField("registration.expiresAt", "到期时间格式不正确")
					}
					ts := t
					zone.Registration.ExpiresAt = &ts
				}
			}
			if reg.RegisteredAt != nil || reg.ExpiresAt != nil {
				zone.Registration.Source = "manual"
				zone.Registration.CheckedAt = nil
			}
			if prevSource != zone.Registration.Source || !timePtrEqual(prevRegisteredAt, zone.Registration.RegisteredAt) || !timePtrEqual(prevExpiresAt, zone.Registration.ExpiresAt) {
				details = append(details, "更新注册信息")
			}
		} else if reg.RegisteredAt != nil || reg.ExpiresAt != nil {
			return nil, InvalidField("registration", "到期信息已锁定，请先解锁后再修改")
		}
	}
	if req.RefreshRDAP {
		if zone.Registration.Locked {
			return nil, InvalidField("registration", "到期信息已锁定，请先解锁后再刷新")
		}
		info, err := s.fetchRegistration(ctx, zone.Name)
		if err != nil || info == nil {
			key := "DNS_RDAP_UNAVAILABLE"
			message := "暂时无法通过 RDAP 或 WHOIS 获取该域名的注册信息，请稍后重试或手动填写"
			if strings.HasSuffix(NormalizeZoneName(zone.Name), ".de") {
				key = "DNS_RDAP_UNAVAILABLE_DENIC"
				message = "DENIC 不公开 .de 域名的到期时间，请使用手动编辑填写"
			}
			return nil, &APIError{Status: 502, Key: key, Message: message}
		}
		ts := now
		merged := mergeRegistrationInfo(*info, zone.Registration)
		merged.CheckedAt = &ts
		merged.Locked = zone.Registration.Locked
		zone.Registration = merged
		details = append(details, "刷新域名注册信息")
	}
	if len(details) > 0 {
		zone.Version++
	}
	zone.UpdatedAt = now
	if err := s.repo.UpdateZone(ctx, zone); err != nil {
		return nil, err
	}
	if len(details) > 0 {
		s.recordAudit(ctx, &actor, DnsAuditLog{Action: "zone.update", AccountID: zone.AccessID, ZoneID: zone.ID, ZoneName: zone.Name, Result: "success", Detail: strings.Join(details, "；"), RequestID: ""})
	}
	s.enrichZone(zone, s.accessMap(ctx))
	return zone, nil
}

func boolLabel(v bool, yes, no string) string {
	if v {
		return yes
	}
	return no
}

func timePtrEqual(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

// UpdateZoneRegistration runs a standalone RDAP refresh for the zone.
func (s *DnsService) RefreshRDAP(ctx context.Context, actor Actor, zoneID string) (*DnsZone, error) {
	return s.UpdateZone(ctx, actor, zoneID, UpdateZoneRequest{RefreshRDAP: true})
}

// Summary returns aggregate statistics for the DNS dashboard.
func (s *DnsService) Summary(ctx context.Context) (*DnsSummary, error) {
	all, err := s.repo.ListZones(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	summary := &DnsSummary{}
	accounts := map[string]bool{}
	for i := range all {
		z := all[i]
		applyExpiryInfoAt(&z, now)
		summary.ManagedZones++
		summary.TotalRecords += z.RecordCount
		accounts[z.AccessID] = true
		state := effectiveZoneSyncState(z.State, z.LastErrorKey)
		if state == "sync_error" {
			summary.SyncErrors++
		} else if state == "sync_warning" {
			summary.SyncWarnings++
		}
		switch z.ExpiryState {
		case ExpiryExpired:
			summary.Expired++
		case ExpiryWithin7:
			summary.Within7Days++
		case ExpiryWithin30:
			summary.Within30Days++
		case ExpiryUnknown:
			summary.ExpiryUnknown++
		}
	}
	summary.Accounts = len(accounts)
	return summary, nil
}

// recordAudit writes an audit log entry, filling defaults and truncating sensitive details.
func (s *DnsService) recordAudit(ctx context.Context, actor *Actor, log DnsAuditLog) {
	if log.ID == "" {
		log.ID = NewDnsID("dna")
	}
	if log.OccurredAt.IsZero() {
		log.OccurredAt = s.now()
	}
	if actor != nil {
		if log.ActorType == "" {
			log.ActorType = actor.Type
		}
		if log.ActorID == "" {
			log.ActorID = actor.ID
		}
		if log.ActorLabel == "" {
			log.ActorLabel = actor.Label
		}
	}
	if log.ActorType == "" {
		log.ActorType = "system"
	}
	if log.Source == "" {
		log.Source = "web"
	}
	if log.Result == "" {
		log.Result = "success"
	}
	log.RecordValue = TruncateValue(log.RecordValue, 120)
	if len([]rune(log.Detail)) > 500 {
		log.Detail = string([]rune(log.Detail)[:500]) + "…"
	}
	if len([]rune(log.ErrorMessage)) > 300 {
		log.ErrorMessage = string([]rune(log.ErrorMessage)[:300]) + "…"
	}
	// Use a detached context so audit writes still complete if the request is cancelled.
	auditCtx := context.WithoutCancel(ctx)
	if err := s.repo.InsertAudit(auditCtx, &log); err != nil {
		app.GetLogger().Warn("failed to write dns audit log", "error", err, "action", log.Action)
	}
}

// ListAudit returns paginated audit logs.
func (s *DnsService) ListAudit(ctx context.Context, filter AuditFilter) (*PageResult[DnsAuditLog], error) {
	page, perPage := normalizePagination(filter.Page, filter.PerPage, 20)
	filter.Page = page
	filter.PerPage = perPage
	items, total, err := s.repo.ListAudit(ctx, filter)
	if err != nil {
		return nil, err
	}
	return &PageResult[DnsAuditLog]{Items: items, Page: page, PerPage: perPage, TotalItems: total, TotalPages: totalPages(total, perPage)}, nil
}

// ListZoneCertificates returns certificates whose names match the zone or its subdomains.
func (s *DnsService) ListZoneCertificates(ctx context.Context, zoneID string) ([]RelatedCertificate, error) {
	zone, err := s.repo.GetZone(ctx, zoneID)
	if err != nil {
		return nil, err
	}
	certificates, err := s.certificateRepository.ListMetadata(ctx)
	if err != nil {
		return nil, err
	}
	zoneName := NormalizeZoneName(zone.Name)
	out := []RelatedCertificate{}
	for _, cert := range certificates {
		names := splitCertNames(cert.SubjectName, cert.SubjectAltNames)
		matched := []string{}
		for _, n := range names {
			norm := NormalizeZoneName(strings.TrimPrefix(n, "*."))
			if norm == zoneName || strings.HasSuffix(norm, "."+zoneName) {
				matched = append(matched, n)
			}
		}
		if len(matched) == 0 {
			continue
		}
		item := RelatedCertificate{
			ID:              cert.Id,
			SubjectName:     cert.SubjectName,
			SubjectAltNames: names,
			IssuerName:      cert.IssuerName,
			IsRevoked:       cert.IsRevoked,
			WorkflowID:      cert.WorkflowId,
			MatchedNames:    matched,
		}
		if !cert.ValidityNotAfter.IsZero() {
			notAfter := cert.ValidityNotAfter
			item.ValidityNotAfter = &notAfter
		}
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].ValidityNotAfter, out[j].ValidityNotAfter
		if a == nil {
			return false
		}
		if b == nil {
			return true
		}
		return a.After(*b)
	})
	return out, nil
}

func splitCertNames(subjectName, sans string) []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		out = append(out, v)
	}
	add(subjectName)
	for _, part := range strings.FieldsFunc(sans, func(r rune) bool { return r == ';' || r == ',' || r == '\n' }) {
		add(part)
	}
	sort.Strings(out)
	return out
}
