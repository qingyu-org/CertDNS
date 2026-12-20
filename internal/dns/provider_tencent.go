package dns

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	dnspod "github.com/go-acme/tencentclouddnspod/v20210323"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	sdkerrors "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/errors"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"

	"qingyu-certdns/internal/domain"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

const (
	tencentProviderKey   = "tencentcloud"
	tencentDefaultLineID = "0"
)

var _ ZoneTTLPolicyProvider = (*tencentCloudProvider)(nil)

func init() {
	caps := ProviderCapabilities{
		RecordTypes:          []string{"A", "AAAA", "CAA", "CNAME", "MX", "NS", "SRV", "TXT"},
		WritableRecordTypes:  []string{"A", "AAAA", "CAA", "CNAME", "MX", "NS", "SRV", "TXT"},
		SupportsAutoTTL:      false,
		MinTTL:               600,
		MaxTTL:               604800,
		DefaultTTL:           600,
		SupportsNativeToggle: true,
		SupportsProxied:      false,
		SupportsLine:         true,
		SupportsWeight:       true,
		SupportsRemark:       true,
		SupportsPort:         true,
		PriorityTypes:        []string{"MX", "SRV"},
		ProxyTypes:           []string{},
		DefaultLineID:        tencentDefaultLineID,
		Lines:                []Line{{ID: tencentDefaultLineID, Name: "默认"}},
	}
	registerProvider(ProviderDefinition{
		ProviderKey:    tencentProviderKey,
		AccessProvider: "tencentcloud",
		DisplayName:    "腾讯云 DNSPod",
		Description:    "腾讯云 DNSPod 域名解析管理，使用 SecretId / SecretKey",
		Capabilities:   caps,
		NewProvider:    newTencentCloudProvider,
	})
}

type tencentCloudProvider struct {
	client *dnspod.Client
}

func newTencentCloudProvider(config map[string]any) (Provider, error) {
	var cfg domain.AccessConfigForTencentCloud
	if err := populateProviderConfig(config, &cfg); err != nil {
		return nil, newProviderError("DNS_PROVIDER_CREDENTIALS_INVALID", "腾讯云授权配置格式不正确", 422, false)
	}
	secretID := strings.TrimSpace(firstNonEmpty(cfg.SecretId, xmaps.GetString(config, "secretID")))
	secretKey := strings.TrimSpace(firstNonEmpty(cfg.SecretKey, xmaps.GetString(config, "secretAccessKey")))
	if secretID == "" || secretKey == "" {
		return nil, newProviderError("DNS_PROVIDER_CREDENTIALS_INVALID", "请填写腾讯云 SecretId 与 SecretKey", 422, false)
	}
	credential := common.NewCredential(secretID, secretKey)
	cpf := profile.NewClientProfile()
	cpf.HttpProfile.Endpoint = "dnspod.tencentcloudapi.com"
	client, err := dnspod.NewClient(credential, "", cpf)
	if err != nil {
		return nil, newProviderError("DNS_PROVIDER_CREDENTIALS_INVALID", "腾讯云 DNSPod 客户端初始化失败", 422, false)
	}
	return &tencentCloudProvider{client: client}, nil
}

func tencentError(err error) error {
	if err == nil {
		return nil
	}
	var sdkErr *sdkerrors.TencentCloudSDKError
	if errors.As(err, &sdkErr) {
		code := sdkErr.Code
		lower := strings.ToLower(code)
		msg := strings.TrimSpace(sdkErr.Message)
		if msg != "" {
			msg = "腾讯云 DNSPod: " + TruncateValue(msg, 180)
		}
		pe := &ProviderError{RequestID: sdkErr.RequestId, Cause: err}
		switch {
		case strings.HasPrefix(code, "AuthFailure") || strings.Contains(lower, "unauthorized") || strings.Contains(lower, "permission") || strings.Contains(lower, "operationdenied"):
			pe.Key, pe.HTTPStatus = "DNS_PROVIDER_PERMISSION", 422
			pe.Message = firstNonEmpty(msg, "腾讯云凭证缺少 DNSPod 管理权限")
		case strings.Contains(lower, "requestlimit") || (strings.Contains(lower, "limitexceeded") && strings.Contains(lower, "request")):
			pe.Key, pe.HTTPStatus, pe.Retryable = "DNS_RATE_LIMITED", 429, true
			pe.Message = firstNonEmpty(msg, "腾讯云 DNSPod 请求过于频繁")
		case strings.Contains(lower, "notfound"):
			pe.Key, pe.HTTPStatus = "DNS_PROVIDER_NOT_FOUND", 404
			pe.Message = firstNonEmpty(msg, "腾讯云 DNSPod 中未找到该资源")
		case strings.HasPrefix(code, "InvalidParameter") || strings.Contains(lower, "invalidparam"):
			pe.Key, pe.HTTPStatus = "DNS_PROVIDER_VALIDATION", 422
			pe.Message = firstNonEmpty(msg, "腾讯云 DNSPod 拒绝了请求参数")
		case strings.HasPrefix(code, "InternalError") || strings.Contains(lower, "serviceunavailable"):
			pe.Key, pe.HTTPStatus, pe.Retryable = "DNS_PROVIDER_UNAVAILABLE", 502, true
			pe.Message = firstNonEmpty(msg, "腾讯云 DNSPod 暂时不可用")
		default:
			pe.Key, pe.HTTPStatus = "DNS_PROVIDER_ERROR", 502
			pe.Message = firstNonEmpty(msg, "腾讯云 DNSPod 请求失败")
		}
		return pe
	}
	return providerTransportError(err, "腾讯云 DNSPod")
}

func tdStr(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func tdU64(v *uint64) uint64 {
	if v == nil {
		return 0
	}
	return *v
}

func tdStrPtr(v string) *string { return &v }

func tdU64Ptr(v uint64) *uint64 { return &v }

func tencentDomainID(zone RemoteZoneRef) (*uint64, error) {
	id, err := strconv.ParseUint(strings.TrimSpace(zone.ExternalID), 10, 64)
	if err != nil || id == 0 {
		return nil, newProviderError("DNS_PROVIDER_VALIDATION", "域名标识无效", 422, false)
	}
	return &id, nil
}

// ZoneTTLPolicy reports the minimum TTL allowed for the domain's DNSPod plan
// and the account's default record TTL. DNSPod exposes the plan grade rather
// than a numeric minimum TTL.
func (p *tencentCloudProvider) ZoneTTLPolicy(ctx context.Context, zone RemoteZoneRef) (ZoneTTLPolicy, error) {
	if err := checkContext(ctx); err != nil {
		return ZoneTTLPolicy{}, err
	}
	id, err := tencentDomainID(zone)
	if err != nil {
		return ZoneTTLPolicy{}, err
	}
	req := &dnspod.DescribeDomainRequest{DomainId: id}
	res, err := dnspod.DescribeDomainWithContext(ctx, p.client, req)
	if err != nil {
		return ZoneTTLPolicy{}, tencentError(err)
	}
	if res == nil || res.Response == nil || res.Response.DomainInfo == nil {
		return ZoneTTLPolicy{}, nil
	}
	info := res.Response.DomainInfo
	policy := ZoneTTLPolicy{DefaultTTL: int(tdU64(info.TTL))}
	if minTTL := tencentMinTTLForGrade(tdStr(info.Grade)); minTTL > 0 {
		policy.MinTTL = minTTL
	}
	return policy, nil
}

// tencentMinTTLForGrade maps DNSPod plan grades to their documented minimum
// TTL values: free 600s, professional 60s, enterprise/ultimate 1s. Legacy
// personal-advanced plans allow 1s while legacy enterprise I plans allow 60s.
func tencentMinTTLForGrade(grade string) int {
	switch strings.ToUpper(strings.TrimSpace(grade)) {
	case "DP_FREE", "D_FREE":
		return 600
	case "DP_PLUS", "D_EXTRA":
		return 60
	case "D_PLUS", "DP_EXTRA", "DP_EXPERT", "DP_ULTRA", "D_EXPERT", "D_ULTRA":
		return 1
	default:
		return 0
	}
}

func (p *tencentCloudProvider) ListZones(ctx context.Context) ([]RemoteZone, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	var zones []RemoteZone
	offset := int64(0)
	limit := int64(100)
	for page := 0; page < 200; page++ {
		req := &dnspod.DescribeDomainListRequest{
			Offset: &offset,
			Limit:  &limit,
		}
		res, err := dnspod.DescribeDomainListWithContext(ctx, p.client, req)
		if err != nil {
			return nil, tencentError(err)
		}
		if res == nil || res.Response == nil || len(res.Response.DomainList) == 0 {
			break
		}
		batch := res.Response.DomainList
		for _, d := range batch {
			if d == nil {
				continue
			}
			rz := RemoteZone{
				ExternalID:  strconv.FormatUint(tdU64(d.DomainId), 10),
				Name:        NormalizeZoneName(tdStr(d.Name)),
				RecordCount: int(tdU64(d.RecordCount)),
				Nameservers: []string{},
			}
			if ts, ok := parseTimeFlexible(tdStr(d.CreatedOn)); ok {
				rz.RemoteCreatedAt = &ts
			}
			zones = append(zones, rz)
		}
		count := len(batch)
		offset += int64(count)
		if res.Response.DomainCountInfo != nil && res.Response.DomainCountInfo.DomainTotal != nil && offset >= int64(*res.Response.DomainCountInfo.DomainTotal) {
			break
		}
		if count < int(limit) {
			break
		}
		if page >= 199 {
			return nil, incompletePaginationError("域名")
		}
	}
	return zones, nil
}

func (p *tencentCloudProvider) ListLines(ctx context.Context, zone RemoteZoneRef) ([]Line, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	domainID, err := tencentDomainID(zone)
	if err != nil {
		return nil, err
	}
	lines := []Line{{ID: tencentDefaultLineID, Name: "默认"}}
	seen := map[string]bool{tencentDefaultLineID: true}

	// The category endpoint returns the plan-aware line hierarchy (for example
	// province-level lines on paid plans). Older accounts may not have access to
	// it, so fall back to the flat line list below.
	categoryReq := &dnspod.DescribeRecordLineCategoryListRequest{
		Domain:   tdStrPtr(zone.Name),
		DomainId: domainID,
	}
	categoryRes, categoryErr := dnspod.DescribeRecordLineCategoryListWithContext(ctx, p.client, categoryReq)
	if categoryErr == nil && categoryRes != nil && categoryRes.Response != nil && len(categoryRes.Response.LineList) > 0 {
		flattenTencentLineItems(&lines, seen, "", categoryRes.Response.LineList)
		return lines, nil
	}

	req := &dnspod.DescribeRecordLineListRequest{
		Domain:   tdStrPtr(zone.Name),
		DomainId: domainID,
	}
	res, err := dnspod.DescribeRecordLineListWithContext(ctx, p.client, req)
	if err != nil {
		return nil, tencentError(err)
	}
	if res != nil && res.Response != nil {
		appendTencentLine := func(id, name string) {
			id = strings.TrimSpace(id)
			if id == "" || seen[id] {
				return
			}
			seen[id] = true
			name = strings.TrimSpace(name)
			if name == "" {
				name = id
			}
			lines = append(lines, Line{ID: id, Name: name})
		}
		for _, l := range res.Response.LineList {
			if l == nil {
				continue
			}
			appendTencentLine(tdStr(l.LineId), tdStr(l.Name))
		}
		for _, g := range res.Response.LineGroupList {
			if g == nil {
				continue
			}
			appendTencentLine(tdStr(g.LineId), tdStr(g.Name))
		}
	}
	return lines, nil
}

func flattenTencentLineItems(out *[]Line, seen map[string]bool, parent string, items []*dnspod.LineItem) {
	for _, item := range items {
		if item == nil {
			continue
		}
		// Useful=false marks lines unavailable for the current domain plan.
		if item.Useful != nil && !*item.Useful {
			continue
		}
		id := strings.TrimSpace(tdStr(item.LineId))
		if id == "" {
			continue
		}
		if !seen[id] {
			seen[id] = true
			name := strings.TrimSpace(tdStr(item.LineName))
			if name == "" {
				name = id
			}
			*out = append(*out, Line{ID: id, Name: name, Parent: parent})
		}
		if len(item.SubGroup) > 0 {
			flattenTencentLineItems(out, seen, id, item.SubGroup)
		}
	}
}

func tencentDecodeRecord(zoneName string, r *dnspod.RecordListItem) RemoteRecord {
	typ := strings.ToUpper(tdStr(r.Type))
	lineID := strings.TrimSpace(tdStr(r.LineId))
	if lineID == "" {
		lineID = tencentDefaultLineID
	}
	lineName := strings.TrimSpace(tdStr(r.Line))
	rec := RemoteRecord{
		ExternalID: strconv.FormatUint(tdU64(r.RecordId), 10),
		Name:       RelativeRecordName(zoneName, tdStr(r.Name)),
		Type:       typ,
		TTL:        int(tdU64(r.TTL)),
		LineID:     lineID,
		LineName:   lineName,
		Enabled:    !strings.EqualFold(tdStr(r.Status), "DISABLE"),
		Remark:     tdStr(r.Remark),
	}
	if rec.TTL <= 0 {
		rec.TTL = 600
	}
	value := tdStr(r.Value)
	switch typ {
	case "CNAME", "NS":
		rec.Value = normalizeHostnameValue(value)
	case "MX":
		rec.Value = normalizeHostnameValue(value)
		if r.MX != nil && *r.MX > 0 {
			rec.Priority = intPtr(int(*r.MX))
		}
	case "SRV":
		if prio, weight, port, target, ok := parseSRVValue(value); ok {
			rec.Value = normalizeHostnameValue(target)
			rec.Priority = intPtr(prio)
			rec.Port = intPtr(port)
			if r.Weight != nil {
				rec.Weight = intPtr(int(*r.Weight))
			} else {
				rec.Weight = intPtr(weight)
			}
		} else {
			rec.Value = normalizeHostnameValue(value)
		}
	case "CAA":
		rec.Value = normalizeCAAValue(value)
	default:
		rec.Value = value
	}
	if r.DefaultNS != nil && *r.DefaultNS {
		rec.ReadOnly = true
		rec.ReadOnlyReason = "DNSPod 系统默认 NS 记录"
	}
	if typ == "SOA" {
		rec.ReadOnly = true
		rec.ReadOnlyReason = "SOA 系统记录"
	}
	return rec
}

func (p *tencentCloudProvider) ListRecords(ctx context.Context, zone RemoteZoneRef) ([]RemoteRecord, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	domainID, err := tencentDomainID(zone)
	if err != nil {
		return nil, err
	}
	zoneName := NormalizeZoneName(zone.Name)
	var records []RemoteRecord
	offset := uint64(0)
	limit := uint64(3000)
	for page := 0; ; page++ {
		req := &dnspod.DescribeRecordListRequest{
			Domain:   tdStrPtr(zoneName),
			DomainId: domainID,
			Offset:   &offset,
			Limit:    &limit,
		}
		res, err := dnspod.DescribeRecordListWithContext(ctx, p.client, req)
		if err != nil {
			return nil, tencentError(err)
		}
		if res == nil || res.Response == nil || len(res.Response.RecordList) == 0 {
			break
		}
		batch := res.Response.RecordList
		for _, r := range batch {
			if r == nil {
				continue
			}
			records = append(records, tencentDecodeRecord(zoneName, r))
		}
		count := len(batch)
		offset += uint64(count)
		done := count < int(limit)
		if res.Response.RecordCountInfo != nil && res.Response.RecordCountInfo.TotalCount != nil && offset >= *res.Response.RecordCountInfo.TotalCount {
			done = true
		}
		if done {
			break
		}
		if page >= 99 {
			return nil, incompletePaginationError("解析记录")
		}
	}
	return records, nil
}

func tencentEncodeValue(input RecordInput) string {
	switch strings.ToUpper(input.Type) {
	case "CNAME", "NS":
		v := normalizeHostnameValue(input.Value)
		if v != "" && !strings.HasSuffix(v, ".") {
			v += "."
		}
		return v
	case "SRV":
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
		target := normalizeHostnameValue(input.Value)
		if target != "." && target != "" && !strings.HasSuffix(target, ".") {
			target += "."
		}
		return fmt.Sprintf("%d %d %d %s", prio, weight, port, target)
	case "CAA":
		return normalizeCAAValue(input.Value)
	default:
		return input.Value
	}
}

func (p *tencentCloudProvider) lineName(ctx context.Context, zone RemoteZoneRef, lineID string) string {
	if lineID == "" || lineID == tencentDefaultLineID {
		return "默认"
	}
	if lines, err := p.ListLines(ctx, zone); err == nil {
		for _, l := range lines {
			if l.ID == lineID {
				return l.Name
			}
		}
	}
	return ""
}

func (p *tencentCloudProvider) CreateRecord(ctx context.Context, zone RemoteZoneRef, input RecordInput) (*RemoteRecord, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	domainID, err := tencentDomainID(zone)
	if err != nil {
		return nil, err
	}
	typ := strings.ToUpper(input.Type)
	ttl := uint64(600)
	if input.TTL != nil {
		ttl = uint64(*input.TTL)
	}
	lineID := strings.TrimSpace(input.LineID)
	if lineID == "" {
		lineID = tencentDefaultLineID
	}
	lineName := p.lineName(ctx, zone, lineID)
	if lineName == "" {
		return nil, newProviderError("DNS_PROVIDER_VALIDATION", "所选解析线路不存在", 422, false)
	}
	req := &dnspod.CreateRecordRequest{
		Domain:       tdStrPtr(NormalizeZoneName(zone.Name)),
		DomainId:     domainID,
		SubDomain:    tdStrPtr(input.Name),
		RecordType:   tdStrPtr(typ),
		RecordLine:   tdStrPtr(lineName),
		Value:        tdStrPtr(tencentEncodeValue(input)),
		TTL:          &ttl,
		Status:       tdStrPtr("ENABLE"),
		RecordLineId: tdStrPtr(lineID),
	}
	if typ == "MX" {
		prio := uint64(10)
		if input.Priority != nil {
			prio = uint64(*input.Priority)
		}
		req.MX = &prio
	}
	if typ == "SRV" && input.Weight != nil {
		w := uint64(*input.Weight)
		req.Weight = &w
	}
	if input.Remark != "" {
		req.Remark = tdStrPtr(input.Remark)
	}
	res, err := dnspod.CreateRecordWithContext(ctx, p.client, req)
	if err != nil {
		return nil, tencentError(err)
	}
	return &RemoteRecord{
		ExternalID: strconv.FormatUint(tdU64(res.Response.RecordId), 10),
		Name:       input.Name,
		Type:       typ,
		Value:      input.Value,
		TTL:        int(ttl),
		Enabled:    true,
		LineID:     lineID,
		LineName:   lineName,
	}, nil
}

func (p *tencentCloudProvider) UpdateRecord(ctx context.Context, zone RemoteZoneRef, current RemoteRecord, input RecordInput) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	if !strings.EqualFold(input.Type, current.Type) {
		return InvalidField("type", "编辑记录时不允许修改记录类型")
	}
	domainID, err := tencentDomainID(zone)
	if err != nil {
		return err
	}
	recordID, err := strconv.ParseUint(strings.TrimSpace(current.ExternalID), 10, 64)
	if err != nil || recordID == 0 {
		return newProviderError("DNS_PROVIDER_VALIDATION", "记录标识无效", 422, false)
	}
	typ := strings.ToUpper(input.Type)
	ttl := uint64(600)
	if input.TTL != nil {
		ttl = uint64(*input.TTL)
	}
	lineID := strings.TrimSpace(input.LineID)
	if lineID == "" {
		lineID = tencentDefaultLineID
	}
	lineName := p.lineName(ctx, zone, lineID)
	if lineName == "" {
		return newProviderError("DNS_PROVIDER_VALIDATION", "所选解析线路不存在", 422, false)
	}
	status := "ENABLE"
	if !current.Enabled {
		status = "DISABLE"
	}
	req := &dnspod.ModifyRecordRequest{
		Domain:       tdStrPtr(NormalizeZoneName(zone.Name)),
		DomainId:     domainID,
		RecordId:     &recordID,
		SubDomain:    tdStrPtr(input.Name),
		RecordType:   tdStrPtr(typ),
		RecordLine:   tdStrPtr(lineName),
		RecordLineId: tdStrPtr(lineID),
		Value:        tdStrPtr(tencentEncodeValue(input)),
		TTL:          &ttl,
		Status:       tdStrPtr(status),
	}
	if typ == "MX" {
		prio := uint64(10)
		if input.Priority != nil {
			prio = uint64(*input.Priority)
		}
		req.MX = &prio
	}
	if typ == "SRV" && input.Weight != nil {
		w := uint64(*input.Weight)
		req.Weight = &w
	}
	if input.Remark != "" {
		req.Remark = tdStrPtr(input.Remark)
	}
	if _, err := dnspod.ModifyRecordWithContext(ctx, p.client, req); err != nil {
		return tencentError(err)
	}
	return nil
}

func (p *tencentCloudProvider) DeleteRecord(ctx context.Context, zone RemoteZoneRef, current RemoteRecord) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	domainID, err := tencentDomainID(zone)
	if err != nil {
		return err
	}
	recordID, err := strconv.ParseUint(strings.TrimSpace(current.ExternalID), 10, 64)
	if err != nil || recordID == 0 {
		return newProviderError("DNS_PROVIDER_VALIDATION", "记录标识无效", 422, false)
	}
	req := &dnspod.DeleteRecordRequest{
		Domain:   tdStrPtr(NormalizeZoneName(zone.Name)),
		DomainId: domainID,
		RecordId: &recordID,
	}
	if _, err := dnspod.DeleteRecordWithContext(ctx, p.client, req); err != nil {
		return tencentError(err)
	}
	return nil
}

func (p *tencentCloudProvider) SetRecordEnabled(ctx context.Context, zone RemoteZoneRef, current RemoteRecord, enabled bool) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	domainID, err := tencentDomainID(zone)
	if err != nil {
		return err
	}
	recordID, err := strconv.ParseUint(strings.TrimSpace(current.ExternalID), 10, 64)
	if err != nil || recordID == 0 {
		return newProviderError("DNS_PROVIDER_VALIDATION", "记录标识无效", 422, false)
	}
	status := "DISABLE"
	if enabled {
		status = "ENABLE"
	}
	req := &dnspod.ModifyRecordStatusRequest{
		Domain:   tdStrPtr(NormalizeZoneName(zone.Name)),
		DomainId: domainID,
		RecordId: &recordID,
		Status:   tdStrPtr(status),
	}
	if _, err := dnspod.ModifyRecordStatusWithContext(ctx, p.client, req); err != nil {
		return tencentError(err)
	}
	return nil
}
