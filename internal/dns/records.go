package dns

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"qingyu-certdns/internal/domain"
)

func (s *DnsService) zoneProvider(ctx context.Context, zoneID string) (*DnsZone, *domain.Access, Provider, ProviderCapabilities, error) {
	zone, err := s.repo.GetZone(ctx, zoneID)
	if err != nil {
		return nil, nil, nil, ProviderCapabilities{}, err
	}
	access, err := s.accessRepository.GetById(ctx, zone.AccessID)
	if err != nil {
		if errors.Is(err, domain.ErrRecordNotFound) {
			return nil, nil, nil, ProviderCapabilities{}, NotFound("授权账户不存在或已删除，请重新添加授权并纳管域名")
		}
		return nil, nil, nil, ProviderCapabilities{}, err
	}
	provider, caps, err := s.providerFor(access)
	if err != nil {
		return nil, nil, nil, ProviderCapabilities{}, err
	}
	return zone, access, provider, caps, nil
}

func (s *DnsService) resolvedZoneProvider(ctx context.Context, zoneID string) (*DnsZone, *domain.Access, Provider, ProviderCapabilities, error) {
	zone, access, provider, caps, err := s.zoneProvider(ctx, zoneID)
	if err != nil {
		return nil, nil, nil, ProviderCapabilities{}, err
	}
	caps = resolveZoneCapabilities(ctx, provider, RemoteZoneRef{ExternalID: zone.ExternalID, Name: zone.Name}, caps)
	return zone, access, provider, caps, nil
}

func remoteFromCached(rec *DnsRecord) RemoteRecord {
	return RemoteRecord{
		ExternalID:     rec.ExternalID,
		Name:           rec.Name,
		Type:           rec.Type,
		Value:          rec.Value,
		TTL:            rec.TTL,
		Priority:       cloneIntPtr(rec.Priority),
		Weight:         cloneIntPtr(rec.Weight),
		Port:           cloneIntPtr(rec.Port),
		LineID:         rec.LineID,
		LineName:       rec.LineName,
		Enabled:        rec.Enabled,
		Proxied:        cloneBoolPtr(rec.Proxied),
		Proxiable:      rec.Proxiable,
		Remark:         rec.Remark,
		ReadOnly:       rec.ReadOnly,
		ReadOnlyReason: rec.ReadOnlyReason,
	}
}

func inputFromRecord(rec *DnsRecord, ttl *int) RecordInput {
	in := RecordInput{
		Name:     rec.Name,
		Type:     rec.Type,
		Value:    rec.Value,
		Priority: cloneIntPtr(rec.Priority),
		Weight:   cloneIntPtr(rec.Weight),
		Port:     cloneIntPtr(rec.Port),
		LineID:   rec.LineID,
		Proxied:  cloneBoolPtr(rec.Proxied),
		Remark:   rec.Remark,
	}
	if ttl != nil {
		in.TTL = intPtr(*ttl)
	} else {
		in.TTL = intPtr(rec.TTL)
	}
	return in
}

// inputForRecordCaps builds an update payload from a cached record while
// dropping fields the provider does not support, so snapshots stay editable.
func inputForRecordCaps(rec *DnsRecord, ttl *int, caps ProviderCapabilities) RecordInput {
	in := inputFromRecord(rec, ttl)
	if in.Priority != nil && !containsString(caps.PriorityTypes, strings.ToUpper(rec.Type)) {
		in.Priority = nil
	}
	if in.Weight != nil && !caps.SupportsWeight && strings.ToUpper(rec.Type) != "SRV" {
		in.Weight = nil
	}
	if in.Port != nil && !caps.SupportsPort && strings.ToUpper(rec.Type) != "SRV" {
		in.Port = nil
	}
	if in.Proxied != nil && (!caps.SupportsProxied || !containsString(caps.ProxyTypes, strings.ToUpper(rec.Type))) {
		in.Proxied = nil
	}
	if in.Remark != "" && !caps.SupportsRemark {
		in.Remark = ""
	}
	if !caps.SupportsLine {
		in.LineID = caps.DefaultLineID
	}
	return in
}

func describeInput(input RecordInput) string {
	parts := []string{input.Type}
	if input.Name == "@" || input.Name == "" {
		parts = append(parts, "@")
	} else {
		parts = append(parts, input.Name)
	}
	value := TruncateValue(input.Value, 80)
	if input.Type == "MX" && input.Priority != nil {
		value = fmt.Sprintf("%d %s", *input.Priority, value)
	}
	if input.Type == "SRV" {
		prio, weight, port := 0, 0, 0
		if input.Priority != nil {
			prio = *input.Priority
		}
		if input.Weight != nil {
			weight = *input.Weight
		}
		if input.Port != nil {
			port = *input.Port
		}
		value = fmt.Sprintf("%d %d %d %s", prio, weight, port, value)
	}
	parts = append(parts, "→", value)
	return strings.Join(parts, " ")
}

func (s *DnsService) auditRecordFailure(ctx context.Context, actor Actor, action string, zone *DnsZone, rec *DnsRecord, value, source string, err error) {
	apiErr := toAPIError(err)
	log := DnsAuditLog{
		Action: action, Source: source, AccountID: zone.AccessID, ZoneID: zone.ID, ZoneName: zone.Name,
		RecordValue: TruncateValue(value, 120), Result: "failure", ErrorKey: apiErr.Key, ErrorMessage: apiErr.Message,
	}
	if rec != nil {
		log.RecordID = rec.ID
		log.RecordName = rec.FQDN
		log.RecordType = rec.Type
	}
	s.recordAudit(ctx, &actor, log)
}

func (s *DnsService) auditRecordSuccess(ctx context.Context, actor Actor, action string, zone *DnsZone, rec *DnsRecord, value, detail, source string) {
	log := DnsAuditLog{
		Action: action, Source: source, AccountID: zone.AccessID, ZoneID: zone.ID, ZoneName: zone.Name,
		RecordValue: TruncateValue(value, 120), Result: "success", Detail: detail,
	}
	if rec != nil {
		log.RecordID = rec.ID
		log.RecordName = rec.FQDN
		log.RecordType = rec.Type
	}
	s.recordAudit(ctx, &actor, log)
}

func (s *DnsService) findCachedRecord(ctx context.Context, zone *DnsZone, externalID string, fallback *RecordInput, remote *RemoteRecord) *DnsRecord {
	records, err := s.repo.ListRecordsByZone(ctx, zone.ID)
	if err == nil {
		if externalID != "" {
			for i := range records {
				if records[i].ExternalID == externalID {
					rec := records[i]
					return &rec
				}
			}
		}
		if fallback != nil {
			for i := range records {
				if records[i].Name == fallback.Name && records[i].Type == fallback.Type && records[i].Value == fallback.Value {
					rec := records[i]
					return &rec
				}
			}
			rec := DnsRecord{
				ZoneID:     zone.ID,
				ExternalID: externalID,
				Name:       fallback.Name,
				FQDN:       RecordFQDN(zone.Name, fallback.Name),
				Type:       fallback.Type,
				Value:      fallback.Value,
				TTL:        capsTTL(fallback),
				Priority:   cloneIntPtr(fallback.Priority),
				Weight:     cloneIntPtr(fallback.Weight),
				Port:       cloneIntPtr(fallback.Port),
				LineID:     fallback.LineID,
				LineName:   fallback.LineID,
				Enabled:    true,
				Proxied:    cloneBoolPtr(fallback.Proxied),
				Remark:     fallback.Remark,
				Version:    1,
			}
			return &rec
		}
	}
	if remote != nil {
		return &DnsRecord{
			ZoneID: zone.ID, ExternalID: remote.ExternalID, Name: remote.Name,
			FQDN: RecordFQDN(zone.Name, remote.Name), Type: remote.Type, Value: remote.Value,
			TTL: remote.TTL, Enabled: remote.Enabled, LineID: remote.LineID, LineName: remote.LineName,
		}
	}
	return nil
}

func capsTTL(input *RecordInput) int {
	if input.TTL != nil {
		return *input.TTL
	}
	return 1
}

// ListRecords returns filtered, paginated records from the local zone snapshot.
func (s *DnsService) ListRecords(ctx context.Context, zoneID string, filter RecordListFilter) (*PageResult[DnsRecord], error) {
	if _, err := s.repo.GetZone(ctx, zoneID); err != nil {
		return nil, err
	}
	all, err := s.repo.ListRecordsByZone(ctx, zoneID)
	if err != nil {
		return nil, err
	}
	kw := strings.ToLower(strings.TrimSpace(filter.Keyword))
	typ := strings.ToUpper(strings.TrimSpace(filter.Type))
	status := strings.ToLower(strings.TrimSpace(filter.Status))
	readOnly := strings.ToLower(strings.TrimSpace(filter.ReadOnly))
	filtered := make([]DnsRecord, 0, len(all))
	for _, rec := range all {
		if typ != "" && rec.Type != typ {
			continue
		}
		if filter.LineID != "" && rec.LineID != filter.LineID {
			continue
		}
		if status == "enabled" && !rec.Enabled {
			continue
		}
		if status == "disabled" && rec.Enabled {
			continue
		}
		if readOnly == "true" && !rec.ReadOnly {
			continue
		}
		if readOnly == "false" && rec.ReadOnly {
			continue
		}
		if kw != "" {
			hay := strings.ToLower(rec.Name + " " + rec.FQDN + " " + rec.Value + " " + rec.Remark + " " + rec.Type)
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		filtered = append(filtered, rec)
	}
	desc := strings.ToLower(filter.SortOrder) == "desc"
	switch filter.SortBy {
	case "type":
		sort.SliceStable(filtered, func(i, j int) bool {
			if filtered[i].Type == filtered[j].Type {
				return filtered[i].Name < filtered[j].Name
			}
			if desc {
				return filtered[i].Type > filtered[j].Type
			}
			return filtered[i].Type < filtered[j].Type
		})
	case "value":
		sort.SliceStable(filtered, func(i, j int) bool {
			if desc {
				return filtered[i].Value > filtered[j].Value
			}
			return filtered[i].Value < filtered[j].Value
		})
	case "ttl":
		sort.SliceStable(filtered, func(i, j int) bool {
			if desc {
				return filtered[i].TTL > filtered[j].TTL
			}
			return filtered[i].TTL < filtered[j].TTL
		})
	case "updatedAt":
		sort.SliceStable(filtered, func(i, j int) bool {
			if desc {
				return filtered[i].ObservedAt.After(filtered[j].ObservedAt)
			}
			return filtered[i].ObservedAt.Before(filtered[j].ObservedAt)
		})
	default:
		sort.SliceStable(filtered, func(i, j int) bool {
			if filtered[i].Name == filtered[j].Name {
				if filtered[i].Type == filtered[j].Type {
					return filtered[i].Value < filtered[j].Value
				}
				return filtered[i].Type < filtered[j].Type
			}
			if desc {
				return filtered[i].Name > filtered[j].Name
			}
			return filtered[i].Name < filtered[j].Name
		})
	}
	page, perPage := normalizePagination(filter.Page, filter.PerPage, 20)
	items, total := paginate(filtered, page, perPage)
	return &PageResult[DnsRecord]{Items: items, Page: page, PerPage: perPage, TotalItems: total, TotalPages: totalPages(total, perPage)}, nil
}

// ZoneCapabilities returns provider capabilities and fallback lines for a zone.
// Provider-reported TTL limits are included when available; live lines are
// loaded separately by ZoneLines when the record form opens.
func (s *DnsService) ZoneCapabilities(ctx context.Context, zoneID string) (*ZoneCapabilitiesResponse, error) {
	_, _, _, caps, err := s.resolvedZoneProvider(ctx, zoneID)
	if err != nil {
		return nil, err
	}
	lines := append([]Line{}, caps.Lines...)
	if lines == nil {
		lines = []Line{}
	}
	return &ZoneCapabilitiesResponse{Capabilities: caps, Lines: lines}, nil
}

// ZoneLines returns live resolution lines for a zone, falling back to the
// provider's static defaults when the lookup fails.
func (s *DnsService) ZoneLines(ctx context.Context, zoneID string) ([]Line, error) {
	zone, _, provider, caps, err := s.zoneProvider(ctx, zoneID)
	if err != nil {
		return nil, err
	}
	lines := append([]Line{}, caps.Lines...)
	if caps.SupportsLine && provider != nil {
		if live, err := provider.ListLines(ctx, RemoteZoneRef{ExternalID: zone.ExternalID, Name: zone.Name}); err == nil && len(live) > 0 {
			lines = live
		}
	}
	if lines == nil {
		lines = []Line{}
	}
	return lines, nil
}

// CreateRecord creates a remote DNS record and refreshes the zone snapshot.
func (s *DnsService) CreateRecord(ctx context.Context, actor Actor, zoneID string, input RecordInput) (*DnsRecord, error) {
	zone, _, provider, caps, err := s.resolvedZoneProvider(ctx, zoneID)
	if err != nil {
		return nil, err
	}
	normalized, apiErr := NormalizeRecordInput(zone.Name, caps, input)
	if apiErr != nil {
		s.auditRecordFailure(ctx, actor, "record.create", zone, nil, input.Value, "web", apiErr)
		return nil, apiErr
	}
	ref := RemoteZoneRef{ExternalID: zone.ExternalID, Name: zone.Name}
	created, err := provider.CreateRecord(ctx, ref, normalized)
	if err != nil {
		s.auditRecordFailure(ctx, actor, "record.create", zone, nil, normalized.Value, "web", err)
		return nil, err
	}
	s.auditRecordSuccess(ctx, actor, "record.create", zone, &DnsRecord{FQDN: RecordFQDN(zone.Name, normalized.Name), Type: normalized.Type}, normalized.Value, "新增解析记录 "+describeInput(normalized), "web")
	warning := s.syncAfterMutation(ctx, actor, zone, "web")
	extID := ""
	if created != nil {
		extID = created.ExternalID
	}
	rec := s.findCachedRecord(ctx, zone, extID, &normalized, created)
	if rec != nil {
		rec.SyncWarning = warning
	} else if warning != nil {
		rec = &DnsRecord{ZoneID: zone.ID, Type: normalized.Type, Value: normalized.Value, SyncWarning: warning}
	}
	return rec, nil
}

func (s *DnsService) checkRecordMutable(rec *DnsRecord, expectedFingerprint string, expectedVersion *int) error {
	if rec.ReadOnly {
		reason := rec.ReadOnlyReason
		if reason == "" {
			reason = "系统默认记录"
		}
		return Unsupported("该记录为只读记录，不能修改：" + reason)
	}
	if expectedFingerprint != "" && expectedFingerprint != rec.Fingerprint {
		return Conflict("DNS_RECORD_CONFLICT", "记录已在别处被修改，请刷新后重试")
	}
	if expectedVersion != nil && *expectedVersion != rec.Version {
		return Conflict("DNS_RECORD_CONFLICT", "记录已在别处被修改，请刷新后重试")
	}
	return nil
}

// UpdateRecord updates a remote record after validation and conflict checks.
func (s *DnsService) UpdateRecord(ctx context.Context, actor Actor, zoneID, recordID string, req UpdateRecordRequest) (*DnsRecord, error) {
	zone, _, provider, caps, err := s.resolvedZoneProvider(ctx, zoneID)
	if err != nil {
		return nil, err
	}
	existing, err := s.repo.GetRecord(ctx, zoneID, recordID)
	if err != nil {
		return nil, err
	}
	if err := s.checkRecordMutable(existing, req.ExpectedFingerprint, req.ExpectedVersion); err != nil {
		s.auditRecordFailure(ctx, actor, "record.update", zone, existing, existing.Value, "web", err)
		return nil, err
	}
	updateInput := req.Input
	if updateInput.LineID == "" {
		updateInput.LineID = existing.LineID
	}
	normalized, apiErr := NormalizeRecordInput(zone.Name, caps, updateInput)
	if apiErr != nil {
		s.auditRecordFailure(ctx, actor, "record.update", zone, existing, req.Input.Value, "web", apiErr)
		return nil, apiErr
	}
	if normalized.Type != existing.Type {
		apiErr = InvalidField("type", "编辑记录时不允许修改记录类型")
		s.auditRecordFailure(ctx, actor, "record.update", zone, existing, existing.Value, "web", apiErr)
		return nil, apiErr
	}
	before := describeInput(inputFromRecord(existing, nil))
	ref := RemoteZoneRef{ExternalID: zone.ExternalID, Name: zone.Name}
	if err := provider.UpdateRecord(ctx, ref, remoteFromCached(existing), normalized); err != nil {
		s.auditRecordFailure(ctx, actor, "record.update", zone, existing, normalized.Value, "web", err)
		return nil, err
	}
	s.auditRecordSuccess(ctx, actor, "record.update", zone, existing, normalized.Value, "修改解析记录："+before+" ⇒ "+describeInput(normalized), "web")
	warning := s.syncAfterMutation(ctx, actor, zone, "web")
	rec := s.findCachedRecord(ctx, zone, existing.ExternalID, &normalized, nil)
	if rec == nil {
		rec = existing
	}
	rec.SyncWarning = warning
	return rec, nil
}

// DeleteRecord deletes a remote record after conflict checks. A non-nil
// SyncWarning means the remote deletion succeeded but the snapshot refresh did not.
func (s *DnsService) DeleteRecord(ctx context.Context, actor Actor, zoneID, recordID, expectedFingerprint, requestID string) (*SyncWarning, error) {
	zone, _, provider, _, err := s.zoneProvider(ctx, zoneID)
	if err != nil {
		return nil, err
	}
	existing, err := s.repo.GetRecord(ctx, zoneID, recordID)
	if err != nil {
		return nil, err
	}
	if err := s.checkRecordMutable(existing, expectedFingerprint, nil); err != nil {
		s.auditRecordFailure(ctx, actor, "record.delete", zone, existing, existing.Value, "web", err)
		return nil, err
	}
	ref := RemoteZoneRef{ExternalID: zone.ExternalID, Name: zone.Name}
	if err := provider.DeleteRecord(ctx, ref, remoteFromCached(existing)); err != nil {
		s.auditRecordFailure(ctx, actor, "record.delete", zone, existing, existing.Value, "web", err)
		return nil, err
	}
	logDetail := "删除解析记录：" + describeInput(inputFromRecord(existing, nil))
	if requestID != "" {
		logDetail += "（请求 " + requestID + "）"
	}
	s.auditRecordSuccess(ctx, actor, "record.delete", zone, existing, existing.Value, logDetail, "web")
	return s.syncAfterMutation(ctx, actor, zone, "web"), nil
}

// SetRecordEnabled enables or disables a remote record using native provider toggles.
func (s *DnsService) SetRecordEnabled(ctx context.Context, actor Actor, zoneID, recordID string, enabled bool, expectedFingerprint, requestID string) (*DnsRecord, error) {
	zone, _, provider, caps, err := s.zoneProvider(ctx, zoneID)
	if err != nil {
		return nil, err
	}
	if !caps.SupportsNativeToggle {
		return nil, Unsupported("当前服务商不支持单独启用或停用解析记录")
	}
	existing, err := s.repo.GetRecord(ctx, zoneID, recordID)
	if err != nil {
		return nil, err
	}
	if err := s.checkRecordMutable(existing, expectedFingerprint, nil); err != nil {
		s.auditRecordFailure(ctx, actor, "record.state", zone, existing, existing.Value, "web", err)
		return nil, err
	}
	ref := RemoteZoneRef{ExternalID: zone.ExternalID, Name: zone.Name}
	if err := provider.SetRecordEnabled(ctx, ref, remoteFromCached(existing), enabled); err != nil {
		s.auditRecordFailure(ctx, actor, boolAction(enabled), zone, existing, existing.Value, "web", err)
		return nil, err
	}
	detail := boolLabel(enabled, "启用解析记录", "停用解析记录")
	s.auditRecordSuccess(ctx, actor, boolAction(enabled), zone, existing, existing.Value, detail, "web")
	warning := s.syncAfterMutation(ctx, actor, zone, "web")
	rec := s.findCachedRecord(ctx, zone, existing.ExternalID, nil, nil)
	if rec == nil {
		rec = existing
	}
	rec.SyncWarning = warning
	return rec, nil
}

func boolAction(enabled bool) string {
	if enabled {
		return "record.enable"
	}
	return "record.disable"
}

// BatchRecords runs a synchronous batch operation with per-item results.
func (s *DnsService) BatchRecords(ctx context.Context, actor Actor, zoneID string, req BatchRecordsRequest) (*RecordBatchResult, error) {
	op := strings.ToLower(strings.TrimSpace(req.Operation))
	switch op {
	case "delete", "enable", "disable", "set_ttl":
	default:
		return nil, InvalidField("operation", "不支持的批量操作类型")
	}
	if len(req.Targets) == 0 {
		return nil, InvalidField("targets", "请选择要操作的解析记录")
	}
	if len(req.Targets) > 200 {
		return nil, InvalidField("targets", "单次批量操作最多 200 条记录")
	}
	if op == "set_ttl" {
		if req.TTL == nil {
			return nil, InvalidField("ttl", "请填写新的 TTL")
		}
		if *req.TTL <= 0 {
			return nil, InvalidField("ttl", "TTL 必须为正整数")
		}
	}
	zone, _, provider, caps, err := s.resolvedZoneProvider(ctx, zoneID)
	if err != nil {
		return nil, err
	}
	if (op == "enable" || op == "disable") && !caps.SupportsNativeToggle {
		return nil, Unsupported("当前服务商不支持单独启用或停用解析记录")
	}
	result := &RecordBatchResult{Operation: op, Items: []RecordBatchItemResult{}}
	ref := RemoteZoneRef{ExternalID: zone.ExternalID, Name: zone.Name}
	seen := map[string]bool{}
	mutated := false
	for _, target := range req.Targets {
		id := strings.TrimSpace(target.RecordID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		rec, err := s.repo.GetRecord(ctx, zoneID, id)
		if err != nil {
			apiErr := toAPIError(err)
			result.Failed++
			result.Items = append(result.Items, RecordBatchItemResult{RecordID: id, Success: false, ErrorKey: apiErr.Key, Message: apiErr.Message})
			continue
		}
		item := RecordBatchItemResult{RecordID: rec.ID, RecordName: rec.FQDN, RecordType: rec.Type, Value: rec.Value}
		if err := s.checkRecordMutable(rec, target.ExpectedFingerprint, nil); err != nil {
			apiErr := toAPIError(err)
			item.ErrorKey, item.Message = apiErr.Key, apiErr.Message
			result.Failed++
			result.Items = append(result.Items, item)
			s.auditRecordFailure(ctx, actor, batchAction(op), zone, rec, rec.Value, "batch", err)
			continue
		}
		var opErr error
		var action string
		var detail string
		switch op {
		case "delete":
			action = "record.delete"
			detail = "批量删除解析记录：" + describeInput(inputFromRecord(rec, nil))
			opErr = provider.DeleteRecord(ctx, ref, remoteFromCached(rec))
		case "enable", "disable":
			enabled := op == "enable"
			action = boolAction(enabled)
			detail = boolLabel(enabled, "批量启用解析记录", "批量停用解析记录")
			opErr = provider.SetRecordEnabled(ctx, ref, remoteFromCached(rec), enabled)
		case "set_ttl":
			action = "record.update"
			normalized, apiErr := NormalizeRecordInput(zone.Name, caps, inputForRecordCaps(rec, req.TTL, caps))
			if apiErr != nil {
				opErr = apiErr
				action = "record.update"
				break
			}
			detail = fmt.Sprintf("批量修改 TTL：%d → %d", rec.TTL, *req.TTL)
			opErr = provider.UpdateRecord(ctx, ref, remoteFromCached(rec), normalized)
			item.Value = rec.Value
		}
		if opErr != nil {
			apiErr := toAPIError(opErr)
			item.ErrorKey, item.Message = apiErr.Key, apiErr.Message
			result.Failed++
			result.Items = append(result.Items, item)
			s.auditRecordFailure(ctx, actor, action, zone, rec, rec.Value, "batch", opErr)
			continue
		}
		mutated = true
		item.Success = true
		result.Succeeded++
		result.Items = append(result.Items, item)
		s.auditRecordSuccess(ctx, actor, action, zone, rec, rec.Value, detail, "batch")
	}
	if mutated {
		result.SyncWarning = s.syncAfterMutation(ctx, actor, zone, "web")
	}
	return result, nil
}

func batchAction(op string) string {
	switch op {
	case "delete":
		return "record.delete"
	case "enable":
		return "record.enable"
	case "disable":
		return "record.disable"
	default:
		return "record.update"
	}
}
