package dns

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	hwauthbasic "github.com/huaweicloud/huaweicloud-sdk-go-v3/core/auth/basic"
	hwconfig "github.com/huaweicloud/huaweicloud-sdk-go-v3/core/config"
	"github.com/huaweicloud/huaweicloud-sdk-go-v3/core/sdkerr"
	hwdns "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/dns/v2"
	hwmodel "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/dns/v2/model"
	hwregion "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/dns/v2/region"
)

const (
	huaweicloudProviderKey = "huaweicloud"
	huaweiDefaultLineID    = "DefaultView"
)

func init() {
	caps := ProviderCapabilities{
		RecordTypes:          []string{"A", "AAAA", "CAA", "CNAME", "MX", "NS", "SRV", "TXT"},
		WritableRecordTypes:  []string{"A", "AAAA", "CAA", "CNAME", "MX", "NS", "SRV", "TXT"},
		SupportsAutoTTL:      false,
		MinTTL:               60,
		MaxTTL:               86400,
		DefaultTTL:           300,
		SupportsNativeToggle: true,
		SupportsProxied:      false,
		SupportsLine:         true,
		SupportsWeight:       false,
		SupportsRemark:       true,
		SupportsPort:         true,
		PriorityTypes:        []string{"MX", "SRV"},
		ProxyTypes:           []string{},
		DefaultLineID:        huaweiDefaultLineID,
		Lines:                []Line{{ID: huaweiDefaultLineID, Name: "默认"}},
	}
	registerProvider(ProviderDefinition{
		ProviderKey:    huaweicloudProviderKey,
		AccessProvider: "huaweicloud",
		DisplayName:    "华为云 DNS",
		Description:    "华为云云解析 DNS，使用 AccessKey 管理公网域名解析",
		Capabilities:   caps,
		NewProvider:    newHuaweiCloudProvider,
	})
}

type huaweiCloudProvider struct {
	client              *hwdns.DnsClient
	enterpriseProjectID string
}

func huaweiRegion(config map[string]any) string {
	if v := strings.TrimSpace(stringConfig(config, "region")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("QINGYU_HUAWEICLOUD_REGION")); v != "" {
		return v
	}
	return "cn-north-4"
}

func newHuaweiCloudProvider(config map[string]any) (Provider, error) {
	accessKeyID := strings.TrimSpace(stringConfig(config, "accessKeyId"))
	secretAccessKey := strings.TrimSpace(stringConfig(config, "secretAccessKey"))
	if accessKeyID == "" || secretAccessKey == "" {
		return nil, newProviderError("DNS_PROVIDER_CREDENTIALS_INVALID", "请填写华为云 AccessKey ID 与 Secret Access Key", 422, false)
	}
	auth, err := hwauthbasic.NewCredentialsBuilder().
		WithAk(accessKeyID).
		WithSk(secretAccessKey).
		SafeBuild()
	if err != nil {
		return nil, newProviderError("DNS_PROVIDER_CREDENTIALS_INVALID", "华为云凭证初始化失败", 422, false)
	}
	region, err := hwregion.SafeValueOf(huaweiRegion(config))
	if err != nil {
		return nil, newProviderError("DNS_PROVIDER_UNAVAILABLE", "不支持华为云区域配置", 422, false)
	}
	httpCfg := hwconfig.DefaultHttpConfig().WithTimeout(25 * time.Second)
	hc, err := hwdns.DnsClientBuilder().
		WithRegion(region).
		WithCredential(auth).
		WithHttpConfig(httpCfg).
		SafeBuild()
	if err != nil {
		return nil, newProviderError("DNS_PROVIDER_CREDENTIALS_INVALID", "华为云 DNS 客户端初始化失败", 422, false)
	}
	return &huaweiCloudProvider{
		client:              hwdns.NewDnsClient(hc),
		enterpriseProjectID: strings.TrimSpace(stringConfig(config, "enterpriseProjectId")),
	}, nil
}

func huaweiError(err error) error {
	if err == nil {
		return nil
	}
	var sre *sdkerr.ServiceResponseError
	if errors.As(err, &sre) {
		code := strings.ToLower(sre.ErrorCode)
		msg := sre.ErrorMessage
		if msg != "" {
			msg = "华为云 DNS: " + TruncateValue(msg, 180)
		}
		switch {
		case sre.StatusCode == http.StatusUnauthorized || sre.StatusCode == http.StatusForbidden ||
			strings.Contains(code, "unauthorized") || strings.Contains(code, "forbidden") || strings.Contains(code, "permission"):
			return &ProviderError{Key: "DNS_PROVIDER_PERMISSION", Message: firstNonEmpty(msg, "华为云凭证缺少 DNS 管理权限"), HTTPStatus: 422, Cause: err}
		case sre.StatusCode == http.StatusTooManyRequests || strings.Contains(code, "throttl") || strings.Contains(code, "too.many"):
			return &ProviderError{Key: "DNS_RATE_LIMITED", Message: firstNonEmpty(msg, "华为云 DNS 请求过于频繁"), HTTPStatus: 429, Retryable: true, Cause: err}
		case sre.StatusCode == http.StatusNotFound || strings.Contains(code, "notfound") || strings.Contains(code, "not.found"):
			return &ProviderError{Key: "DNS_PROVIDER_NOT_FOUND", Message: firstNonEmpty(msg, "华为云 DNS 中未找到该资源"), HTTPStatus: 404, Cause: err}
		case sre.StatusCode >= 500:
			return &ProviderError{Key: "DNS_PROVIDER_UNAVAILABLE", Message: firstNonEmpty(msg, "华为云 DNS 暂时不可用"), HTTPStatus: 502, Retryable: true, Cause: err}
		case strings.Contains(code, "invalid") || sre.StatusCode == http.StatusBadRequest:
			return &ProviderError{Key: "DNS_PROVIDER_VALIDATION", Message: firstNonEmpty(msg, "华为云 DNS 拒绝了请求"), HTTPStatus: 422, Cause: err}
		default:
			return &ProviderError{Key: "DNS_PROVIDER_ERROR", Message: firstNonEmpty(msg, "华为云 DNS 请求失败"), HTTPStatus: 502, Cause: err}
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &ProviderError{Key: "DNS_PROVIDER_TIMEOUT", Message: "华为云 DNS 响应超时", HTTPStatus: 504, Retryable: true, Cause: err}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &ProviderError{Key: "DNS_PROVIDER_TIMEOUT", Message: "华为云 DNS 响应超时", HTTPStatus: 504, Retryable: true, Cause: err}
	}
	return &ProviderError{Key: "DNS_PROVIDER_UNAVAILABLE", Message: "无法连接华为云 DNS", HTTPStatus: 502, Retryable: true, Cause: err}
}

func hwStr(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func hwI32(v *int32) int {
	if v == nil {
		return 0
	}
	return int(*v)
}

func hwI32Ptr(v int) *int32 {
	out := int32(v)
	return &out
}

func hwStrPtr(v string) *string { return &v }

func hwBool(v *bool) bool {
	if v == nil {
		return false
	}
	return *v
}

func (p *huaweiCloudProvider) ListZones(ctx context.Context) ([]RemoteZone, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	var zones []RemoteZone
	offset := int32(0)
	limit := int32(100)
	for page := 0; page < 200; page++ {
		req := &hwmodel.ListPublicZonesRequest{
			Offset: &offset,
			Limit:  &limit,
		}
		if p.enterpriseProjectID != "" {
			req.EnterpriseProjectId = hwStrPtr(p.enterpriseProjectID)
		}
		res, err := p.client.ListPublicZones(req)
		if err != nil {
			return nil, huaweiError(err)
		}
		if res == nil || res.Zones == nil || len(*res.Zones) == 0 {
			break
		}
		for _, z := range *res.Zones {
			if hwStr(z.Id) == "" {
				continue
			}
			rz := RemoteZone{
				ExternalID:  hwStr(z.Id),
				Name:        NormalizeZoneName(hwStr(z.Name)),
				RecordCount: hwI32(z.RecordNum),
			}
			if ts, ok := parseTimeFlexible(hwStr(z.CreatedAt)); ok {
				rz.RemoteCreatedAt = &ts
			}
			zones = append(zones, rz)
		}
		count := len(*res.Zones)
		offset += int32(count)
		if res.Metadata != nil && res.Metadata.TotalCount != nil && offset >= *res.Metadata.TotalCount {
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

func (p *huaweiCloudProvider) ListLines(ctx context.Context, zone RemoteZoneRef) ([]Line, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	fallback := []Line{{ID: huaweiDefaultLineID, Name: "默认"}}
	var lines []Line
	offset := int32(0)
	limit := int32(100)
	seen := map[string]bool{}
	for page := 0; page < 50; page++ {
		req := &hwmodel.ListPublicZoneLinesRequest{ZoneId: zone.ExternalID, Offset: &offset, Limit: &limit}
		res, err := p.client.ListPublicZoneLines(req)
		if err != nil || res == nil || res.Lines == nil || len(*res.Lines) == 0 {
			break
		}
		for _, l := range *res.Lines {
			id := strings.TrimSpace(hwStr(l.Line))
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			name := strings.TrimSpace(hwStr(l.LineName))
			if name == "" {
				name = id
			}
			lines = append(lines, Line{ID: id, Name: name})
		}
		count := len(*res.Lines)
		offset += int32(count)
		if count < int(limit) {
			break
		}
	}
	if len(lines) == 0 {
		return fallback, nil
	}
	return lines, nil
}

func (p *huaweiCloudProvider) ListRecords(ctx context.Context, zone RemoteZoneRef) ([]RemoteRecord, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	zoneName := NormalizeZoneName(zone.Name)
	lines := []Line{}
	if ls, err := p.ListLines(ctx, zone); err == nil {
		lines = ls
	}
	lineNames := map[string]string{}
	for _, l := range lines {
		lineNames[l.ID] = l.Name
	}
	var records []RemoteRecord
	offset := int32(0)
	limit := int32(100)
	for page := 0; ; page++ {
		req := &hwmodel.ListRecordSetsWithLineRequest{
			ZoneId: hwStrPtr(zone.ExternalID),
			Offset: &offset,
			Limit:  &limit,
		}
		res, err := p.client.ListRecordSetsWithLine(req)
		if err != nil {
			return nil, huaweiError(err)
		}
		if res == nil || res.Recordsets == nil || len(*res.Recordsets) == 0 {
			break
		}
		batch := *res.Recordsets
		for _, rs := range batch {
			if hwStr(rs.Id) == "" {
				continue
			}
			values := []string{}
			if rs.Records != nil {
				values = *rs.Records
			}
			if len(values) == 0 {
				values = []string{""}
			}
			lineID := strings.TrimSpace(hwStr(rs.Line))
			if lineID == "" {
				lineID = huaweiDefaultLineID
			}
			lineName := strings.TrimSpace(hwStr(rs.LineName))
			if lineName == "" {
				lineName = lineNames[lineID]
			}
			if lineName == "" {
				lineName = lineID
			}
			typ := strings.ToUpper(hwStr(rs.Type))
			for idx, raw := range values {
				rec := RemoteRecord{
					ExternalID: huaweiComposeID(hwStr(rs.Id), idx, len(values)),
					Name:       RelativeRecordName(zoneName, hwStr(rs.Name)),
					Type:       typ,
					TTL:        hwI32(rs.Ttl),
					LineID:     lineID,
					LineName:   lineName,
					Enabled:    !strings.EqualFold(hwStr(rs.Status), "DISABLE"),
					Remark:     hwStr(rs.Description),
					Weight:     intOrNil(hwI32(rs.Weight)),
				}
				if rec.TTL <= 0 {
					rec.TTL = 300
				}
				if rs.Default != nil && *rs.Default {
					rec.ReadOnly = true
					rec.ReadOnlyReason = "服务商系统默认记录"
				}
				if typ == "SOA" {
					rec.ReadOnly = true
					rec.ReadOnlyReason = "SOA 系统记录"
				}
				rec.Value, rec.Priority, rec.Port = huaweiDecodeValue(typ, raw)
				if typ == "SRV" {
					if _, w, _, _, ok := parseSRVValueForHuawei(raw); ok {
						rec.Weight = intPtr(w)
					}
				}
				records = append(records, rec)
			}
		}
		count := len(batch)
		offset += int32(count)
		if res.Metadata != nil && res.Metadata.TotalCount != nil && offset >= *res.Metadata.TotalCount {
			break
		}
		if count < int(limit) {
			break
		}
		if page >= 199 {
			return nil, incompletePaginationError("解析记录")
		}
	}
	return records, nil
}

func intOrNil(v int) *int {
	if v <= 0 {
		return nil
	}
	return intPtr(v)
}

func huaweiComposeID(id string, idx, total int) string {
	if total <= 1 {
		return id
	}
	return fmt.Sprintf("%s#%d", id, idx)
}

func huaweiSplitID(remoteID string) (string, int, bool) {
	id := remoteID
	idx := 0
	hasIdx := false
	if pos := strings.LastIndex(remoteID, "#"); pos > 0 {
		if n, err := strconv.Atoi(remoteID[pos+1:]); err == nil && n >= 0 {
			id = remoteID[:pos]
			idx = n
			hasIdx = true
		}
	}
	return id, idx, hasIdx
}

func parseSRVValueForHuawei(raw string) (prio, weight, port int, target string, ok bool) {
	return parseSRVValue(raw)
}

func huaweiDecodeValue(typ, raw string) (value string, priority, port *int) {
	switch typ {
	case "CNAME", "NS":
		return normalizeHostnameValue(raw), nil, nil
	case "MX":
		fields := strings.Fields(strings.TrimSpace(raw))
		if len(fields) >= 2 {
			if prio, err := strconv.Atoi(fields[0]); err == nil {
				return normalizeHostnameValue(strings.Join(fields[1:], " ")), intPtr(prio), nil
			}
		}
		return normalizeHostnameValue(raw), nil, nil
	case "SRV":
		if prio, weight, portNum, target, ok := parseSRVValue(raw); ok {
			_ = weight
			return normalizeHostnameValue(target), intPtr(prio), intPtr(portNum)
		}
		return raw, nil, nil
	case "CAA":
		return normalizeCAAValue(raw), nil, nil
	default:
		return raw, nil, nil
	}
}

func huaweiEncodeValue(input RecordInput) string {
	typ := strings.ToUpper(input.Type)
	withDot := func(v string) string {
		if v == "." {
			return v
		}
		v = normalizeHostnameValue(v)
		if v != "" && !strings.HasSuffix(v, ".") {
			v += "."
		}
		return v
	}
	switch typ {
	case "CNAME", "NS":
		return withDot(input.Value)
	case "MX":
		prio := 10
		if input.Priority != nil {
			prio = *input.Priority
		}
		return fmt.Sprintf("%d %s", prio, withDot(input.Value))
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
		return fmt.Sprintf("%d %d %d %s", prio, weight, port, withDot(input.Value))
	case "CAA":
		return normalizeCAAValue(input.Value)
	default:
		return input.Value
	}
}

func huaweiFQDNWithDot(zone RemoteZoneRef, relName string) string {
	fqdn := RecordFQDN(NormalizeZoneName(zone.Name), relName)
	if !strings.HasSuffix(fqdn, ".") {
		fqdn += "."
	}
	return fqdn
}

func (p *huaweiCloudProvider) CreateRecord(ctx context.Context, zone RemoteZoneRef, input RecordInput) (*RemoteRecord, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	ttl := int32(300)
	if input.TTL != nil {
		ttl = int32(*input.TTL)
	}
	records := []string{huaweiEncodeValue(input)}
	body := &hwmodel.CreateRecordSetWithLineRequestBody{
		Name:    huaweiFQDNWithDot(zone, input.Name),
		Type:    strings.ToUpper(input.Type),
		Ttl:     &ttl,
		Records: &records,
	}
	if input.Remark != "" {
		body.Description = hwStrPtr(input.Remark)
	}
	if input.LineID != "" && input.LineID != huaweiDefaultLineID && input.LineID != "default" {
		body.Line = hwStrPtr(input.LineID)
	}
	res, err := p.client.CreateRecordSetWithLine(&hwmodel.CreateRecordSetWithLineRequest{
		ZoneId: zone.ExternalID,
		Body:   body,
	})
	if err != nil {
		return nil, huaweiError(err)
	}
	id := ""
	if res != nil {
		id = hwStr(res.Id)
	}
	return &RemoteRecord{
		ExternalID: id,
		Name:       input.Name,
		Type:       strings.ToUpper(input.Type),
		Value:      input.Value,
		TTL:        int(ttl),
		Enabled:    true,
		LineID:     input.LineID,
	}, nil
}

func (p *huaweiCloudProvider) showRecordSet(ctx context.Context, zone RemoteZoneRef, remoteID string) (*hwmodel.ShowRecordSetResponse, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	baseID, _, _ := huaweiSplitID(remoteID)
	res, err := p.client.ShowRecordSet(&hwmodel.ShowRecordSetRequest{
		ZoneId:      zone.ExternalID,
		RecordsetId: baseID,
	})
	if err != nil {
		return nil, huaweiError(err)
	}
	return res, nil
}

func (p *huaweiCloudProvider) UpdateRecord(ctx context.Context, zone RemoteZoneRef, current RemoteRecord, input RecordInput) error {
	if !strings.EqualFold(input.Type, current.Type) {
		return InvalidField("type", "编辑记录时不允许修改记录类型")
	}
	if input.LineID != "" && current.LineID != "" && input.LineID != current.LineID {
		return Unsupported("华为云 DNS 不支持修改已存在记录的线路")
	}
	rs, err := p.showRecordSet(ctx, zone, current.ExternalID)
	if err != nil {
		return err
	}
	baseID, idx, hasIdx := huaweiSplitID(current.ExternalID)
	oldValues := []string{}
	if rs.Records != nil {
		oldValues = append(oldValues, *rs.Records...)
	}
	newValues := make([]string, 0, len(oldValues)+1)
	if len(oldValues) == 0 {
		newValues = append(newValues, huaweiEncodeValue(input))
	} else if hasIdx && idx >= 0 && idx < len(oldValues) {
		for i, v := range oldValues {
			if i == idx {
				newValues = append(newValues, huaweiEncodeValue(input))
			} else {
				newValues = append(newValues, v)
			}
		}
	} else {
		newValues = append(newValues, huaweiEncodeValue(input))
	}
	ttl := int32(300)
	if input.TTL != nil {
		ttl = int32(*input.TTL)
	}
	body := &hwmodel.UpdateRecordSetReq{
		Name:    hwStrPtr(huaweiFQDNWithDot(zone, input.Name)),
		Type:    hwStrPtr(strings.ToUpper(input.Type)),
		Ttl:     &ttl,
		Records: &newValues,
	}
	if input.Remark != "" {
		body.Description = hwStrPtr(input.Remark)
	}
	if _, err := p.client.UpdateRecordSet(&hwmodel.UpdateRecordSetRequest{ZoneId: zone.ExternalID, RecordsetId: baseID, Body: body}); err != nil {
		return huaweiError(err)
	}
	return nil
}

func (p *huaweiCloudProvider) DeleteRecord(ctx context.Context, zone RemoteZoneRef, current RemoteRecord) error {
	rs, err := p.showRecordSet(ctx, zone, current.ExternalID)
	if err != nil {
		return err
	}
	baseID, idx, hasIdx := huaweiSplitID(current.ExternalID)
	oldValues := []string{}
	if rs.Records != nil {
		oldValues = append(oldValues, *rs.Records...)
	}
	if len(oldValues) > 1 && hasIdx && idx >= 0 && idx < len(oldValues) {
		remaining := make([]string, 0, len(oldValues)-1)
		for i, v := range oldValues {
			if i != idx {
				remaining = append(remaining, v)
			}
		}
		body := &hwmodel.UpdateRecordSetReq{
			Name:    rs.Name,
			Type:    rs.Type,
			Ttl:     rs.Ttl,
			Records: &remaining,
		}
		if rs.Description != nil {
			body.Description = rs.Description
		}
		if _, err := p.client.UpdateRecordSet(&hwmodel.UpdateRecordSetRequest{ZoneId: zone.ExternalID, RecordsetId: baseID, Body: body}); err != nil {
			return huaweiError(err)
		}
		return nil
	}
	if _, err := p.client.DeleteRecordSet(&hwmodel.DeleteRecordSetRequest{ZoneId: zone.ExternalID, RecordsetId: baseID}); err != nil {
		return huaweiError(err)
	}
	return nil
}

func (p *huaweiCloudProvider) SetRecordEnabled(ctx context.Context, zone RemoteZoneRef, current RemoteRecord, enabled bool) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	baseID, _, _ := huaweiSplitID(current.ExternalID)
	status := "DISABLE"
	if enabled {
		status = "ENABLE"
	}
	_, err := p.client.SetRecordSetsStatus(&hwmodel.SetRecordSetsStatusRequest{
		RecordsetId: baseID,
		Body:        &hwmodel.SetRecordSetsStatusRequestBody{Status: status},
	})
	if err != nil {
		return huaweiError(err)
	}
	return nil
}
