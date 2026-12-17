package dns

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	cloudflareProviderKey = "cloudflare"
	cloudflareDefaultBase = "https://api.cloudflare.com/client/v4"
)

func init() {
	caps := ProviderCapabilities{
		RecordTypes:          []string{"A", "AAAA", "CAA", "CNAME", "MX", "NS", "SRV", "TXT"},
		WritableRecordTypes:  []string{"A", "AAAA", "CAA", "CNAME", "MX", "NS", "SRV", "TXT"},
		SupportsAutoTTL:      true,
		MinTTL:               60,
		MaxTTL:               86400,
		DefaultTTL:           1,
		SupportsNativeToggle: false,
		SupportsProxied:      true,
		SupportsLine:         false,
		SupportsWeight:       false,
		SupportsRemark:       true,
		SupportsPort:         true,
		PriorityTypes:        []string{"MX", "SRV"},
		ProxyTypes:           []string{"AAAA", "CNAME", "A"},
		DefaultLineID:        "default",
		Lines:                []Line{{ID: "default", Name: "默认"}},
	}
	registerProvider(ProviderDefinition{
		ProviderKey:    cloudflareProviderKey,
		AccessProvider: "cloudflare",
		DisplayName:    "Cloudflare",
		Description:    "Cloudflare DNS，使用 API Token 管理域名解析",
		Capabilities:   caps,
		NewProvider:    newCloudflareProvider,
	})
}

type cloudflareProvider struct {
	baseURL string
	token   string
	client  *http.Client
}

func newCloudflareProvider(config map[string]any) (Provider, error) {
	token := strings.TrimSpace(stringConfig(config, "apiToken"))
	if token == "" {
		return nil, newProviderError("DNS_PROVIDER_CREDENTIALS_INVALID", "请先填写 Cloudflare API Token", 422, false)
	}
	baseURL := strings.TrimRight(strings.TrimSpace(stringConfig(config, "apiBaseUrl")), "/")
	if baseURL == "" {
		baseURL = cloudflareDefaultBase
	}
	return &cloudflareProvider{
		baseURL: baseURL,
		token:   token,
		client:  &http.Client{Timeout: 25 * time.Second},
	}, nil
}

type cfErrorItem struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type cfResultInfo struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	TotalCount int `json:"total_count"`
	TotalPages int `json:"total_pages"`
}

type cfEnvelope struct {
	Success    bool            `json:"success"`
	Errors     []cfErrorItem   `json:"errors"`
	Result     json.RawMessage `json:"result"`
	ResultInfo *cfResultInfo   `json:"result_info"`
}

func (p *cloudflareProvider) do(ctx context.Context, method, path string, query url.Values, body any) (*cfEnvelope, error) {
	endpoint := p.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to encode request: %w", err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := p.client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, &ProviderError{Key: "DNS_PROVIDER_TIMEOUT", Message: "Cloudflare 响应超时", HTTPStatus: 504, Retryable: true, Cause: err}
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return nil, &ProviderError{Key: "DNS_PROVIDER_TIMEOUT", Message: "Cloudflare 响应超时", HTTPStatus: 504, Retryable: true, Cause: err}
		}
		return nil, &ProviderError{Key: "DNS_PROVIDER_UNAVAILABLE", Message: "无法连接 Cloudflare", HTTPStatus: 502, Retryable: true, Cause: err}
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, &ProviderError{Key: "DNS_PROVIDER_UNAVAILABLE", Message: "读取 Cloudflare 响应失败", HTTPStatus: 502, Retryable: true, Cause: err}
	}
	var env cfEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		// Non-JSON errors (e.g. proxy error pages) must not leak raw bodies.
		if resp.StatusCode >= 400 {
			return nil, cloudflareStatusError(resp.StatusCode, "")
		}
		return nil, newProviderError("DNS_PROVIDER_UNAVAILABLE", "Cloudflare 返回了无法解析的响应", 502, true)
	}
	if !env.Success || resp.StatusCode >= 400 {
		msg := ""
		if len(env.Errors) > 0 {
			msg = strings.TrimSpace(env.Errors[0].Message)
		}
		return nil, cloudflareStatusError(resp.StatusCode, msg)
	}
	return &env, nil
}

func cloudflareStatusError(status int, message string) *ProviderError {
	msg := ""
	if message != "" {
		msg = "Cloudflare: " + TruncateValue(message, 180)
	}
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		// Provider permission errors must not use 401/403: the PocketBase
		// client treats those as local login failures and logs the user out.
		return &ProviderError{Key: "DNS_PROVIDER_PERMISSION", Message: firstNonEmpty(msg, "Cloudflare 授权缺少 DNS 管理权限"), HTTPStatus: 422}
	case http.StatusTooManyRequests:
		return &ProviderError{Key: "DNS_RATE_LIMITED", Message: firstNonEmpty(msg, "Cloudflare 请求过于频繁，请稍后重试"), HTTPStatus: 429, Retryable: true}
	case http.StatusNotFound:
		return &ProviderError{Key: "DNS_PROVIDER_NOT_FOUND", Message: firstNonEmpty(msg, "Cloudflare 中未找到该资源"), HTTPStatus: 404}
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return &ProviderError{Key: "DNS_PROVIDER_VALIDATION", Message: firstNonEmpty(msg, "Cloudflare 拒绝了请求参数"), HTTPStatus: 422}
	default:
		if status >= 500 || status == 0 {
			return &ProviderError{Key: "DNS_PROVIDER_UNAVAILABLE", Message: firstNonEmpty(msg, "Cloudflare 暂时不可用"), HTTPStatus: 502, Retryable: true}
		}
		return &ProviderError{Key: "DNS_PROVIDER_ERROR", Message: firstNonEmpty(msg, "Cloudflare 请求失败"), HTTPStatus: 502}
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

type cfZone struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Status      string   `json:"status"`
	NameServers []string `json:"name_servers"`
	CreatedOn   string   `json:"created_on"`
}

type cfRecordData struct {
	Flags    *int   `json:"flags,omitempty"`
	Tag      string `json:"tag,omitempty"`
	Value    string `json:"value,omitempty"`
	Priority *int   `json:"priority,omitempty"`
	Weight   *int   `json:"weight,omitempty"`
	Port     *int   `json:"port,omitempty"`
	Target   string `json:"target,omitempty"`
	Service  string `json:"service,omitempty"`
	Proto    string `json:"proto,omitempty"`
	Name     string `json:"name,omitempty"`
}

type cfRecord struct {
	ID        string        `json:"id"`
	ZoneID    string        `json:"zone_id"`
	ZoneName  string        `json:"zone_name"`
	Name      string        `json:"name"`
	Type      string        `json:"type"`
	Content   string        `json:"content"`
	Proxiable bool          `json:"proxiable"`
	Proxied   bool          `json:"proxied"`
	TTL       int           `json:"ttl"`
	Priority  *int          `json:"priority,omitempty"`
	Comment   string        `json:"comment,omitempty"`
	Data      *cfRecordData `json:"data,omitempty"`
}

func (p *cloudflareProvider) ListZones(ctx context.Context) ([]RemoteZone, error) {
	var zones []RemoteZone
	page := 1
	for {
		query := url.Values{}
		query.Set("page", strconv.Itoa(page))
		query.Set("per_page", "50")
		env, err := p.do(ctx, http.MethodGet, "/zones", query, nil)
		if err != nil {
			return nil, err
		}
		var batch []cfZone
		if err := json.Unmarshal(env.Result, &batch); err != nil {
			return nil, newProviderError("DNS_PROVIDER_UNAVAILABLE", "Cloudflare 域名列表解析失败", 502, true)
		}
		for _, z := range batch {
			rz := RemoteZone{
				ExternalID:  z.ID,
				Name:        NormalizeZoneName(z.Name),
				Nameservers: lowerAll(z.NameServers),
			}
			if ts, ok := parseTimeFlexible(z.CreatedOn); ok {
				rz.RemoteCreatedAt = &ts
			}
			zones = append(zones, rz)
		}
		done := len(batch) < 50
		if env.ResultInfo != nil && env.ResultInfo.TotalPages > 0 {
			done = page >= env.ResultInfo.TotalPages
		}
		if done {
			break
		}
		if page >= 200 {
			return nil, incompletePaginationError("域名")
		}
		page++
	}
	return zones, nil
}

func (p *cloudflareProvider) ListRecords(ctx context.Context, zone RemoteZoneRef) ([]RemoteRecord, error) {
	zoneName := NormalizeZoneName(zone.Name)
	var records []RemoteRecord
	page := 1
	for {
		query := url.Values{}
		query.Set("page", strconv.Itoa(page))
		query.Set("per_page", "100")
		env, err := p.do(ctx, http.MethodGet, fmt.Sprintf("/zones/%s/dns_records", url.PathEscape(zone.ExternalID)), query, nil)
		if err != nil {
			return nil, err
		}
		var batch []cfRecord
		if err := json.Unmarshal(env.Result, &batch); err != nil {
			return nil, newProviderError("DNS_PROVIDER_UNAVAILABLE", "Cloudflare 解析记录解析失败", 502, true)
		}
		for _, rec := range batch {
			records = append(records, cfRecordToRemote(zoneName, rec))
		}
		done := len(batch) < 100
		if env.ResultInfo != nil && env.ResultInfo.TotalPages > 0 {
			done = page >= env.ResultInfo.TotalPages
		}
		if done {
			break
		}
		if page >= 200 {
			return nil, incompletePaginationError("解析记录")
		}
		page++
	}
	return records, nil
}

func cfRecordToRemote(zoneName string, rec cfRecord) RemoteRecord {
	typ := strings.ToUpper(rec.Type)
	r := RemoteRecord{
		ExternalID: rec.ID,
		Name:       RelativeRecordName(zoneName, rec.Name),
		Type:       typ,
		Value:      rec.Content,
		TTL:        rec.TTL,
		Enabled:    true,
		Remark:     rec.Comment,
		LineID:     "default",
		LineName:   "默认",
	}
	if r.TTL <= 0 {
		r.TTL = 1
	}
	if rec.Proxiable {
		r.Proxiable = true
		r.Proxied = boolPtr(rec.Proxied)
	}
	switch typ {
	case "MX":
		r.Value = normalizeHostnameValue(rec.Content)
		r.Priority = cloneIntPtr(rec.Priority)
		if r.Priority == nil {
			r.Priority = intPtr(10)
		}
	case "SRV":
		if rec.Data != nil && (rec.Data.Target != "" || rec.Data.Port != nil) {
			r.Value = normalizeHostnameValue(rec.Data.Target)
			r.Priority = cloneIntPtr(rec.Data.Priority)
			r.Weight = cloneIntPtr(rec.Data.Weight)
			r.Port = cloneIntPtr(rec.Data.Port)
		} else {
			prio, weight, port, target, ok := parseSRVValue(rec.Content)
			if ok {
				r.Priority, r.Weight, r.Port = intPtr(prio), intPtr(weight), intPtr(port)
				r.Value = normalizeHostnameValue(target)
			}
		}
	case "CAA":
		if rec.Data != nil && rec.Data.Tag != "" {
			flags := 0
			if rec.Data.Flags != nil {
				flags = *rec.Data.Flags
			}
			r.Value = fmt.Sprintf(`%d %s "%s"`, flags, strings.ToLower(rec.Data.Tag), rec.Data.Value)
		} else {
			r.Value = normalizeCAAValue(rec.Content)
		}
	case "CNAME", "NS":
		r.Value = normalizeHostnameValue(rec.Content)
	case "TXT":
		r.Value = rec.Content
	}
	return r
}

func normalizeCAAValue(value string) string {
	m := caaRe.FindStringSubmatch(strings.TrimSpace(value))
	if m == nil {
		return strings.TrimSpace(value)
	}
	return fmt.Sprintf(`%s %s "%s"`, m[1], strings.ToLower(m[2]), strings.TrimSpace(m[3]))
}

func parseSRVValue(value string) (priority, weight, port int, target string, ok bool) {
	fields := strings.Fields(strings.TrimSpace(value))
	if len(fields) < 4 {
		return 0, 0, 0, "", false
	}
	var err1, err2, err3 error
	priority, err1 = strconv.Atoi(fields[0])
	weight, err2 = strconv.Atoi(fields[1])
	port, err3 = strconv.Atoi(fields[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, "", false
	}
	return priority, weight, port, strings.Join(fields[3:], " "), true
}

func parseCAA(value string) (flags int, tag, caaValue string, ok bool) {
	m := caaRe.FindStringSubmatch(strings.TrimSpace(value))
	if m == nil {
		return 0, "", "", false
	}
	if _, err := fmt.Sscanf(m[1], "%d", &flags); err != nil {
		return 0, "", "", false
	}
	return flags, strings.ToLower(m[2]), strings.TrimSpace(m[3]), true
}

func splitSRVName(relName string) (service, proto, host string) {
	parts := strings.Split(relName, ".")
	service = parts[0]
	if len(parts) > 1 {
		proto = parts[1]
	}
	if len(parts) > 2 {
		host = strings.Join(parts[2:], ".")
	}
	return
}

func (p *cloudflareProvider) buildRecordBody(zone RemoteZoneRef, input RecordInput) map[string]any {
	zoneName := NormalizeZoneName(zone.Name)
	fqdn := RecordFQDN(zoneName, input.Name)
	ttl := 1
	if input.TTL != nil {
		ttl = *input.TTL
	}
	body := map[string]any{
		"type": strings.ToUpper(input.Type),
		"name": fqdn,
		"ttl":  ttl,
	}
	if input.Remark != "" {
		body["comment"] = input.Remark
	}
	if input.Proxied != nil {
		body["proxied"] = *input.Proxied
	}
	switch strings.ToUpper(input.Type) {
	case "MX":
		body["content"] = normalizeHostnameValue(input.Value)
		prio := 10
		if input.Priority != nil {
			prio = *input.Priority
		}
		body["priority"] = prio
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
		service, proto, host := splitSRVName(input.Name)
		dataName := zoneName
		if host != "" {
			dataName = host + "." + zoneName
		}
		body["data"] = map[string]any{
			"priority": prio,
			"weight":   weight,
			"port":     port,
			"target":   normalizeHostnameValue(input.Value),
			"service":  service,
			"proto":    proto,
			"name":     dataName,
		}
	case "CAA":
		flags, tag, caaValue, ok := parseCAA(input.Value)
		if ok {
			body["data"] = map[string]any{
				"flags": flags,
				"tag":   tag,
				"value": caaValue,
			}
		}
	case "TXT":
		body["content"] = input.Value
	case "A", "AAAA", "CNAME", "NS":
		body["content"] = input.Value
	default:
		body["content"] = input.Value
	}
	return body
}

func (p *cloudflareProvider) CreateRecord(ctx context.Context, zone RemoteZoneRef, input RecordInput) (*RemoteRecord, error) {
	body := p.buildRecordBody(zone, input)
	env, err := p.do(ctx, http.MethodPost, fmt.Sprintf("/zones/%s/dns_records", url.PathEscape(zone.ExternalID)), nil, body)
	if err != nil {
		return nil, err
	}
	var rec cfRecord
	if err := json.Unmarshal(env.Result, &rec); err != nil {
		return nil, newProviderError("DNS_PROVIDER_UNAVAILABLE", "Cloudflare 返回了解析失败的数据", 502, true)
	}
	r := cfRecordToRemote(NormalizeZoneName(zone.Name), rec)
	return &r, nil
}

func (p *cloudflareProvider) UpdateRecord(ctx context.Context, zone RemoteZoneRef, current RemoteRecord, input RecordInput) error {
	body := p.buildRecordBody(zone, input)
	_, err := p.do(ctx, http.MethodPut, fmt.Sprintf("/zones/%s/dns_records/%s", url.PathEscape(zone.ExternalID), url.PathEscape(current.ExternalID)), nil, body)
	return err
}

func (p *cloudflareProvider) DeleteRecord(ctx context.Context, zone RemoteZoneRef, current RemoteRecord) error {
	_, err := p.do(ctx, http.MethodDelete, fmt.Sprintf("/zones/%s/dns_records/%s", url.PathEscape(zone.ExternalID), url.PathEscape(current.ExternalID)), nil, nil)
	return err
}

func (p *cloudflareProvider) SetRecordEnabled(ctx context.Context, zone RemoteZoneRef, current RemoteRecord, enabled bool) error {
	return Unsupported("Cloudflare 不支持单独启用/停用解析记录，可通过代理状态控制流量")
}

func (p *cloudflareProvider) ListLines(ctx context.Context, zone RemoteZoneRef) ([]Line, error) {
	return []Line{{ID: "default", Name: "默认"}}, nil
}

func lowerAll(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(strings.ToLower(v))
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func parseTimeFlexible(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	candidates := []string{value}
	// PocketBase stores date fields with a space separator (e.g. "2027-01-15 00:00:00.000Z").
	if normalized := strings.Replace(value, " ", "T", 1); normalized != value {
		candidates = append(candidates, normalized)
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04",
		"2006-01-02",
	}
	for _, candidate := range candidates {
		for _, layout := range layouts {
			if t, err := time.Parse(layout, candidate); err == nil {
				return t.UTC(), true
			}
		}
	}
	return time.Time{}, false
}
