package dns

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	"github.com/alibabacloud-go/tea/dara"
	"github.com/alibabacloud-go/tea/tea"
	alidns "github.com/go-acme/alidns-20150109/v5/client"

	"qingyu-certdns/internal/domain"
	xmaps "qingyu-certdns/pkg/utils/maps"
)

const aliyunProviderKey = "aliyun"

var _ ZoneTTLPolicyProvider = (*aliyunProvider)(nil)

func init() {
	caps := ProviderCapabilities{
		RecordTypes:          []string{"A", "AAAA", "CAA", "CNAME", "MX", "NS", "SRV", "TXT"},
		WritableRecordTypes:  []string{"A", "AAAA", "CAA", "CNAME", "MX", "NS", "SRV", "TXT"},
		SupportsAutoTTL:      false,
		MinTTL:               600,
		MaxTTL:               86400,
		DefaultTTL:           600,
		SupportsNativeToggle: true,
		SupportsProxied:      false,
		SupportsLine:         true,
		SupportsWeight:       false,
		SupportsRemark:       false,
		SupportsPort:         true,
		PriorityTypes:        []string{"MX", "SRV"},
		ProxyTypes:           []string{},
		DefaultLineID:        "default",
		Lines:                []Line{{ID: "default", Name: "默认"}},
	}
	registerProvider(ProviderDefinition{
		ProviderKey:    aliyunProviderKey,
		AccessProvider: "aliyun",
		DisplayName:    "阿里云 DNS",
		Description:    "阿里云云解析 DNS，使用 AccessKey 管理公网域名解析",
		Capabilities:   caps,
		NewProvider:    newAliyunProvider,
	})
}

type aliyunProvider struct {
	client     *alidns.Client
	linesMu    sync.Mutex
	linesCache map[string][]Line
}

func newAliyunProvider(config map[string]any) (Provider, error) {
	var accessCfg domain.AccessConfigForAliyun
	if err := populateProviderConfig(config, &accessCfg); err != nil {
		return nil, newProviderError("DNS_PROVIDER_CREDENTIALS_INVALID", "阿里云授权配置格式不正确", 422, false)
	}
	accessKeyID := strings.TrimSpace(accessCfg.AccessKeyId)
	accessKeySecret := strings.TrimSpace(accessCfg.AccessKeySecret)
	if accessKeyID == "" || accessKeySecret == "" {
		return nil, newProviderError("DNS_PROVIDER_CREDENTIALS_INVALID", "请填写阿里云 AccessKey ID 与 AccessKey Secret", 422, false)
	}
	endpoint := strings.TrimSpace(xmaps.GetString(config, "endpoint"))
	if endpoint == "" {
		endpoint = "alidns.aliyuncs.com"
	}
	cfg := new(openapi.Config).
		SetAccessKeyId(accessKeyID).
		SetAccessKeySecret(accessKeySecret).
		SetEndpoint(endpoint).
		SetRegionId("cn-hangzhou")
	client, err := alidns.NewClient(cfg)
	if err != nil {
		return nil, newProviderError("DNS_PROVIDER_CREDENTIALS_INVALID", "阿里云 DNS 客户端初始化失败", 422, false)
	}
	return &aliyunProvider{client: client, linesCache: map[string][]Line{}}, nil
}

func aliyunRuntime() *dara.RuntimeOptions {
	return &dara.RuntimeOptions{ReadTimeout: tea.Int(25000), ConnectTimeout: tea.Int(10000)}
}

// ZoneTTLPolicy reports the minimum TTL allowed for the domain's current
// Alibaba Cloud DNS edition. DescribeDomainInfo only includes MinTtl when
// detailed attributes are requested.
func (p *aliyunProvider) ZoneTTLPolicy(ctx context.Context, zone RemoteZoneRef) (ZoneTTLPolicy, error) {
	if err := checkContext(ctx); err != nil {
		return ZoneTTLPolicy{}, err
	}
	req := &alidns.DescribeDomainInfoRequest{}
	req.SetDomainName(zone.Name).SetNeedDetailAttributes(true)
	res, err := alidns.DescribeDomainInfoWithOptions(p.client, req, aliyunRuntime())
	if err != nil {
		return ZoneTTLPolicy{}, aliyunError(err)
	}
	if res == nil {
		return ZoneTTLPolicy{}, nil
	}
	body := res.GetBody()
	if body == nil {
		return ZoneTTLPolicy{}, nil
	}
	policy := ZoneTTLPolicy{}
	minTTL := int(dara.Int64Value(body.GetMinTtl()))
	if minTTL <= 0 {
		minTTL = aliyunVersionMinTTL(dara.StringValue(body.GetVersionCode()))
	}
	if minTTL > 0 {
		policy.MinTTL = minTTL
	}
	return policy, nil
}

func aliyunVersionMinTTL(versionCode string) int {
	switch strings.ToLower(strings.TrimSpace(versionCode)) {
	case "mianfei", "version_personal":
		return 600
	case "version_enterprise_advanced":
		return 1
	default:
		return 0
	}
}

func aliyunError(err error) error {
	if err == nil {
		return nil
	}
	var statusCode int
	var code, message string
	var daraErr *dara.SDKError
	var teaErr *tea.SDKError
	switch {
	case errors.As(err, &daraErr):
		if daraErr.StatusCode != nil {
			statusCode = *daraErr.StatusCode
		}
		code = dara.StringValue(daraErr.Code)
		message = dara.StringValue(daraErr.Message)
	case errors.As(err, &teaErr):
		if teaErr.StatusCode != nil {
			statusCode = *teaErr.StatusCode
		}
		code = tea.StringValue(teaErr.Code)
		message = tea.StringValue(teaErr.Message)
	default:
		return providerTransportError(err, "阿里云 DNS")
	}
	lowerCode := strings.ToLower(code)
	msg := ""
	if message != "" {
		msg = "阿里云 DNS: " + TruncateValue(message, 180)
	}
	switch {
	case strings.Contains(lowerCode, "invalidaccesskeyid"), strings.Contains(lowerCode, "signaturedoesnotmatch"), strings.Contains(lowerCode, "invalidsecuritytoken"):
		return &ProviderError{Key: "DNS_PROVIDER_CREDENTIALS_INVALID", Message: firstNonEmpty(msg, "阿里云 AccessKey 无效"), HTTPStatus: 422, Cause: err}
	case statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden || strings.Contains(lowerCode, "forbidden") || strings.Contains(lowerCode, "nopermission") || strings.Contains(lowerCode, "unauthorized"):
		return &ProviderError{Key: "DNS_PROVIDER_PERMISSION", Message: firstNonEmpty(msg, "阿里云 AccessKey 缺少云解析 DNS 权限"), HTTPStatus: 422, Cause: err}
	case statusCode == http.StatusTooManyRequests || strings.Contains(lowerCode, "throttling"):
		return &ProviderError{Key: "DNS_RATE_LIMITED", Message: firstNonEmpty(msg, "阿里云 DNS 请求过于频繁"), HTTPStatus: 429, Retryable: true, Cause: err}
	case statusCode == http.StatusNotFound || strings.Contains(lowerCode, "notfound") || strings.Contains(lowerCode, "notexist"):
		return &ProviderError{Key: "DNS_PROVIDER_NOT_FOUND", Message: firstNonEmpty(msg, "阿里云 DNS 中未找到该资源"), HTTPStatus: 404, Cause: err}
	case statusCode >= 500:
		return &ProviderError{Key: "DNS_PROVIDER_UNAVAILABLE", Message: firstNonEmpty(msg, "阿里云 DNS 暂时不可用"), HTTPStatus: 502, Retryable: true, Cause: err}
	default:
		return &ProviderError{Key: "DNS_PROVIDER_VALIDATION", Message: firstNonEmpty(msg, "阿里云 DNS 拒绝了请求"), HTTPStatus: 422, Cause: err}
	}
}

func (p *aliyunProvider) ListZones(ctx context.Context) ([]RemoteZone, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	var zones []RemoteZone
	for page := int64(1); page <= 200; page++ {
		req := &alidns.DescribeDomainsRequest{}
		req.SetPageNumber(page).SetPageSize(100)
		res, err := alidns.DescribeDomainsWithOptions(p.client, req, aliyunRuntime())
		if err != nil {
			return nil, aliyunError(err)
		}
		body := res.GetBody()
		if body == nil {
			break
		}
		domains := body.GetDomains()
		if domains == nil {
			break
		}
		list := domains.GetDomain()
		for _, d := range list {
			if d == nil {
				continue
			}
			rz := RemoteZone{
				ExternalID:  dara.StringValue(d.GetDomainName()),
				Name:        NormalizeZoneName(dara.StringValue(d.GetDomainName())),
				Nameservers: lowerAll(daraStringList(d.GetDnsServers())),
			}
			zones = append(zones, rz)
		}
		total := dara.Int64Value(body.GetTotalCount())
		if len(list) == 0 {
			if total > 0 && int64(len(zones)) < total {
				return nil, incompletePaginationError("域名")
			}
			break
		}
		if total > 0 {
			if int64(len(zones)) >= total {
				break
			}
		} else if len(list) < 100 {
			break
		}
		if page >= 200 {
			return nil, incompletePaginationError("域名")
		}
	}
	return zones, nil
}

func daraStringList(servers *alidns.DescribeDomainsResponseBodyDomainsDomainDnsServers) []string {
	if servers == nil {
		return nil
	}
	out := make([]string, 0, len(servers.GetDnsServer()))
	for _, v := range servers.GetDnsServer() {
		if v != nil {
			out = append(out, *v)
		}
	}
	return out
}

func (p *aliyunProvider) linesForZone(ctx context.Context, zoneName string) []Line {
	p.linesMu.Lock()
	if cached, ok := p.linesCache[zoneName]; ok && len(cached) > 0 {
		p.linesMu.Unlock()
		return cached
	}
	p.linesMu.Unlock()

	fallback := []Line{{ID: "default", Name: "默认"}}
	if err := checkContext(ctx); err != nil {
		return fallback
	}
	req := &alidns.DescribeSupportLinesRequest{}
	req.SetDomainName(zoneName)
	res, err := alidns.DescribeSupportLinesWithOptions(p.client, req, aliyunRuntime())
	if err != nil || res.GetBody() == nil || res.GetBody().GetRecordLines() == nil {
		return fallback
	}
	lines := make([]Line, 0, 16)
	seen := map[string]bool{}
	for _, l := range res.GetBody().GetRecordLines().GetRecordLine() {
		if l == nil {
			continue
		}
		id := strings.TrimSpace(dara.StringValue(l.GetLineCode()))
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		name := strings.TrimSpace(dara.StringValue(l.GetLineDisplayName()))
		if name == "" {
			name = strings.TrimSpace(dara.StringValue(l.GetLineName()))
		}
		if name == "" {
			name = id
		}
		parent := strings.TrimSpace(dara.StringValue(l.GetFatherCode()))
		if parent == id {
			parent = ""
		}
		lines = append(lines, Line{ID: id, Name: name, Parent: parent})
	}
	if len(lines) == 0 {
		lines = fallback
	}
	p.linesMu.Lock()
	p.linesCache[zoneName] = lines
	p.linesMu.Unlock()
	return lines
}

func (p *aliyunProvider) ListLines(ctx context.Context, zone RemoteZoneRef) ([]Line, error) {
	return p.linesForZone(ctx, NormalizeZoneName(zone.Name)), nil
}

func (p *aliyunProvider) ListRecords(ctx context.Context, zone RemoteZoneRef) ([]RemoteRecord, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	zoneName := NormalizeZoneName(zone.Name)
	lines := p.linesForZone(ctx, zoneName)
	lineNames := make(map[string]string, len(lines))
	for _, l := range lines {
		lineNames[l.ID] = l.Name
	}
	var records []RemoteRecord
	for page := int64(1); page <= 200; page++ {
		req := &alidns.DescribeDomainRecordsRequest{}
		req.SetDomainName(zoneName).SetPageNumber(page).SetPageSize(100)
		res, err := alidns.DescribeDomainRecordsWithOptions(p.client, req, aliyunRuntime())
		if err != nil {
			return nil, aliyunError(err)
		}
		body := res.GetBody()
		if body == nil || body.GetDomainRecords() == nil {
			break
		}
		list := body.GetDomainRecords().GetRecord()
		for _, rec := range list {
			if rec == nil {
				continue
			}
			records = append(records, aliyunRecordToRemote(zoneName, lineNames, rec))
		}
		total := dara.Int64Value(body.GetTotalCount())
		if len(list) == 0 {
			if total > 0 && int64(len(records)) < total {
				return nil, incompletePaginationError("解析记录")
			}
			break
		}
		if total > 0 {
			if int64(len(records)) >= total {
				break
			}
		} else if len(list) < 100 {
			break
		}
		if page >= 200 {
			return nil, incompletePaginationError("解析记录")
		}
	}
	return records, nil
}

func aliyunRecordToRemote(zoneName string, lineNames map[string]string, rec *alidns.DescribeDomainRecordsResponseBodyDomainRecordsRecord) RemoteRecord {
	typ := strings.ToUpper(dara.StringValue(rec.GetType()))
	lineID := strings.TrimSpace(dara.StringValue(rec.GetLine()))
	if lineID == "" {
		lineID = "default"
	}
	lineName := resolveLineName(lineID, "", lineNames)
	r := RemoteRecord{
		ExternalID: dara.StringValue(rec.GetRecordId()),
		Name:       RelativeRecordName(zoneName, dara.StringValue(rec.GetRR())),
		Type:       typ,
		Value:      dara.StringValue(rec.GetValue()),
		TTL:        int(dara.Int64Value(rec.GetTTL())),
		LineID:     lineID,
		LineName:   lineName,
		Enabled:    strings.EqualFold(dara.StringValue(rec.GetStatus()), "ENABLE"),
		Remark:     dara.StringValue(rec.GetRemark()),
	}
	if prio := dara.Int64Value(rec.GetPriority()); prio > 0 {
		r.Priority = intPtr(int(prio))
	}
	if weight := dara.Int32Value(rec.GetWeight()); weight > 0 {
		r.Weight = intPtr(int(weight))
	}
	if dara.BoolValue(rec.GetLocked()) {
		r.ReadOnly = true
		r.ReadOnlyReason = "服务商锁定"
	}
	if r.TTL <= 0 {
		r.TTL = 600
	}
	switch typ {
	case "MX":
		r.Value = normalizeHostnameValue(r.Value)
	case "SRV":
		if prio, weight, port, target, ok := parseSRVValue(r.Value); ok {
			r.Priority, r.Weight, r.Port = intPtr(prio), intPtr(weight), intPtr(port)
			r.Value = normalizeHostnameValue(target)
		}
	case "CAA":
		r.Value = normalizeCAAValue(r.Value)
	case "CNAME", "NS":
		r.Value = normalizeHostnameValue(r.Value)
	}
	if r.Name == "@" && typ == "NS" {
		r.ReadOnly = true
		r.ReadOnlyReason = "根域名默认 NS 记录"
	}
	return r
}

func aliyunRecordValue(input RecordInput) (value string, priority *int64) {
	typ := strings.ToUpper(input.Type)
	switch typ {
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
		return fmt.Sprintf("%d %d %d %s", prio, weight, port, normalizeHostnameValue(input.Value)), nil
	case "MX":
		if input.Priority != nil {
			v := int64(*input.Priority)
			priority = &v
		}
		return normalizeHostnameValue(input.Value), priority
	case "CAA":
		return normalizeCAAValue(input.Value), nil
	case "CNAME", "NS":
		return normalizeHostnameValue(input.Value), nil
	default:
		return input.Value, nil
	}
}

func (p *aliyunProvider) CreateRecord(ctx context.Context, zone RemoteZoneRef, input RecordInput) (*RemoteRecord, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	value, priority := aliyunRecordValue(input)
	req := &alidns.AddDomainRecordRequest{}
	req.SetDomainName(NormalizeZoneName(zone.Name)).
		SetRR(input.Name).
		SetType(strings.ToUpper(input.Type)).
		SetValue(value).
		SetTTL(int64(*input.TTL)).
		SetLine(firstNonEmpty(input.LineID, "default"))
	if priority != nil {
		req.SetPriority(*priority)
	}
	res, err := alidns.AddDomainRecordWithOptions(p.client, req, aliyunRuntime())
	if err != nil {
		return nil, aliyunError(err)
	}
	id := ""
	if res.GetBody() != nil {
		id = dara.StringValue(res.GetBody().GetRecordId())
	}
	return &RemoteRecord{ExternalID: id, Name: input.Name, Type: input.Type, Value: input.Value, TTL: *input.TTL, LineID: input.LineID, Enabled: true}, nil
}

func (p *aliyunProvider) UpdateRecord(ctx context.Context, zone RemoteZoneRef, current RemoteRecord, input RecordInput) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	value, priority := aliyunRecordValue(input)
	req := &alidns.UpdateDomainRecordRequest{}
	req.SetRecordId(current.ExternalID).
		SetRR(input.Name).
		SetType(strings.ToUpper(input.Type)).
		SetValue(value).
		SetTTL(int64(*input.TTL)).
		SetLine(firstNonEmpty(input.LineID, "default"))
	if priority != nil {
		req.SetPriority(*priority)
	}
	if _, err := alidns.UpdateDomainRecordWithOptions(p.client, req, aliyunRuntime()); err != nil {
		return aliyunError(err)
	}
	return nil
}

func (p *aliyunProvider) DeleteRecord(ctx context.Context, zone RemoteZoneRef, current RemoteRecord) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	req := &alidns.DeleteDomainRecordRequest{}
	req.SetRecordId(current.ExternalID)
	if _, err := alidns.DeleteDomainRecordWithOptions(p.client, req, aliyunRuntime()); err != nil {
		return aliyunError(err)
	}
	return nil
}

func (p *aliyunProvider) SetRecordEnabled(ctx context.Context, zone RemoteZoneRef, current RemoteRecord, enabled bool) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	req := &alidns.SetDomainRecordStatusRequest{}
	status := "Disable"
	if enabled {
		status = "Enable"
	}
	req.SetRecordId(current.ExternalID).SetStatus(status)
	if _, err := alidns.SetDomainRecordStatusWithOptions(p.client, req, aliyunRuntime()); err != nil {
		return aliyunError(err)
	}
	return nil
}
