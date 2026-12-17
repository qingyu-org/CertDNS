package dns

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
)

var (
	labelRe     = regexp.MustCompile(`^[a-z0-9_](?:[a-z0-9_-]{0,61}[a-z0-9_])?$`)
	hostLabelRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	caaRe       = regexp.MustCompile(`^(\d{1,3})\s+([A-Za-z][A-Za-z0-9]*)\s+"([^"]*)"$`)
	srvNameRe   = regexp.MustCompile(`^_[A-Za-z0-9-]+\._(tcp|udp|tls|sctp)(\..+)?$`)
)

// NormalizeZoneName normalizes a domain name to lowercase without a trailing dot.
func NormalizeZoneName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimSuffix(name, ".")
	return strings.ToLower(name)
}

// NormalizeRecordName converts user input into a relative host name.
// The apex is represented by "@".
func NormalizeRecordName(zoneName, name string) (string, *APIError) {
	zoneName = NormalizeZoneName(zoneName)
	name = strings.TrimSpace(name)
	name = strings.TrimSuffix(name, ".")
	name = strings.ToLower(name)

	if name == "" || name == "@" || name == zoneName {
		return "@", nil
	}
	// Accept an FQDN and convert it to a relative host name.
	if zoneName != "" && strings.HasSuffix(name, "."+zoneName) {
		name = strings.TrimSuffix(name, "."+zoneName)
		if name == "" {
			return "@", nil
		}
	}
	if strings.HasPrefix(name, ".") || strings.Contains(name, "..") {
		return "", InvalidField("name", "主机记录格式不正确")
	}
	labels := strings.Split(name, ".")
	if len(labels) == 0 || len(name) > 253 {
		return "", InvalidField("name", "主机记录过长或格式不正确")
	}
	for i, label := range labels {
		if label == "*" {
			if i != 0 {
				return "", InvalidField("name", "通配符 * 只能作为最左侧标签")
			}
			continue
		}
		if !labelRe.MatchString(label) {
			return "", InvalidField("name", fmt.Sprintf("主机记录标签 %q 不合法", label))
		}
	}
	return name, nil
}

// RecordFQDN builds the fully qualified domain name for a relative host name.
func RecordFQDN(zoneName, relName string) string {
	zoneName = NormalizeZoneName(zoneName)
	if relName == "" || relName == "@" {
		return zoneName
	}
	return relName + "." + zoneName
}

// RelativeRecordName extracts the relative host name from an FQDN.
func RelativeRecordName(zoneName, fqdn string) string {
	zoneName = NormalizeZoneName(zoneName)
	fqdn = NormalizeZoneName(fqdn)
	if fqdn == zoneName || fqdn == "" {
		return "@"
	}
	suffix := "." + zoneName
	if strings.HasSuffix(fqdn, suffix) {
		return strings.TrimSuffix(fqdn, suffix)
	}
	return fqdn
}

func isValidHostname(value string, allowWildcard bool) bool {
	value = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(value)), ".")
	if value == "" || len(value) > 253 {
		return false
	}
	labels := strings.Split(value, ".")
	for i, label := range labels {
		if label == "*" && allowWildcard && i == 0 {
			continue
		}
		if !hostLabelRe.MatchString(label) {
			return false
		}
	}
	return true
}

func normalizeHostnameValue(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimSuffix(value, ".")
	return strings.ToLower(value)
}

// NormalizeRecordInput validates and normalizes a create/update payload against
// provider capabilities.
func NormalizeRecordInput(zoneName string, caps ProviderCapabilities, in RecordInput) (RecordInput, *APIError) {
	out := in
	typ := strings.ToUpper(strings.TrimSpace(in.Type))
	out.Type = typ
	if typ == "" {
		return out, InvalidField("type", "请选择记录类型")
	}
	if !containsString(caps.WritableRecordTypes, typ) {
		return out, InvalidField("type", fmt.Sprintf("当前服务商不支持写入 %s 记录", typ))
	}

	name, apiErr := NormalizeRecordName(zoneName, in.Name)
	if apiErr != nil {
		return out, apiErr
	}
	if typ == "SRV" {
		if !srvNameRe.MatchString(name) {
			return out, InvalidField("name", "SRV 主机记录格式应为 _service._proto 或 _service._proto.host")
		}
	} else if strings.HasPrefix(name, "*.") && !containsString([]string{"A", "AAAA", "CNAME", "TXT", "MX", "CAA"}, typ) {
		return out, InvalidField("name", "该记录类型不支持通配符主机记录")
	} else if name == "*" && !containsString([]string{"A", "AAAA", "CNAME", "TXT", "MX", "CAA"}, typ) {
		return out, InvalidField("name", "该记录类型不支持通配符主机记录")
	}
	out.Name = name

	value := in.Value
	switch typ {
	case "A":
		addr, err := netip.ParseAddr(strings.TrimSpace(value))
		if err != nil || !addr.Is4() {
			return out, InvalidField("value", "请输入合法的 IPv4 地址")
		}
		out.Value = addr.String()
	case "AAAA":
		addr, err := netip.ParseAddr(strings.TrimSpace(value))
		if err != nil || !addr.Is6() || addr.Is4In6() {
			return out, InvalidField("value", "请输入合法的 IPv6 地址")
		}
		out.Value = addr.String()
	case "CNAME", "NS":
		if !isValidHostname(value, false) {
			return out, InvalidField("value", "请输入合法的目标域名")
		}
		out.Value = normalizeHostnameValue(value)
		if typ == "CNAME" && name == "@" {
			// Most providers reject apex CNAME; leave it to provider-specific
			// flattening features, but warn early for clarity.
			return out, InvalidField("name", "根域名不支持 CNAME 记录，请使用 A/AAAA/ALIAS 或子域名")
		}
	case "TXT":
		// TXT values may legitimately contain leading or trailing spaces; only
		// reject empty or whitespace-only content and preserve the rest verbatim.
		if strings.TrimSpace(value) == "" {
			return out, InvalidField("value", "TXT 记录内容不能为空")
		}
		if len(value) > 4096 {
			return out, InvalidField("value", "TXT 记录内容过长（最多 4096 字节）")
		}
		for _, r := range value {
			if r < 0x20 && r != '\t' || r == 0x7f {
				return out, InvalidField("value", "TXT 记录内容不能包含控制字符或换行")
			}
		}
		out.Value = value
	case "MX":
		if !isValidHostname(value, false) {
			return out, InvalidField("value", "请输入合法的邮件服务器域名")
		}
		out.Value = normalizeHostnameValue(value)
		if in.Priority == nil {
			p := 10
			out.Priority = &p
		} else if *in.Priority < 0 || *in.Priority > 65535 {
			return out, InvalidField("priority", "优先级需在 0-65535 之间")
		} else {
			p := *in.Priority
			out.Priority = &p
		}
	case "SRV":
		if !isValidHostname(value, false) && value != "." {
			return out, InvalidField("value", "请输入合法的 SRV 目标主机")
		}
		if value == "." {
			out.Value = "."
		} else {
			out.Value = normalizeHostnameValue(value)
		}
		prio := 0
		if in.Priority != nil {
			prio = *in.Priority
		}
		if prio < 0 || prio > 65535 {
			return out, InvalidField("priority", "优先级需在 0-65535 之间")
		}
		weight := 0
		if in.Weight != nil {
			weight = *in.Weight
		}
		if weight < 0 || weight > 65535 {
			return out, InvalidField("weight", "权重需在 0-65535 之间")
		}
		if in.Port == nil || *in.Port < 1 || *in.Port > 65535 {
			return out, InvalidField("port", "端口需在 1-65535 之间")
		}
		port := *in.Port
		out.Priority, out.Weight, out.Port = &prio, &weight, &port
	case "CAA":
		m := caaRe.FindStringSubmatch(strings.TrimSpace(value))
		if m == nil {
			return out, InvalidField("value", `CAA 格式应为：0 issue "letsencrypt.org"`)
		}
		flags := 0
		if _, err := fmt.Sscanf(m[1], "%d", &flags); err != nil || flags < 0 || flags > 255 {
			return out, InvalidField("value", "CAA flags 需在 0-255 之间")
		}
		tag := strings.ToLower(m[2])
		caaValue := strings.TrimSpace(m[3])
		if caaValue == "" {
			return out, InvalidField("value", "CAA 记录值不能为空")
		}
		out.Value = fmt.Sprintf(`%d %s "%s"`, flags, tag, caaValue)
	default:
		// Unknown/read-only types cannot be written because of the capability
		// check above.
		return out, InvalidField("type", fmt.Sprintf("当前服务商不支持写入 %s 记录", typ))
	}

	// TTL validation and defaults.
	ttl := caps.DefaultTTL
	if ttl <= 0 {
		ttl = caps.MinTTL
	}
	if in.TTL != nil {
		ttl = *in.TTL
	}
	if ttl == 1 && caps.SupportsAutoTTL {
		out.TTL = intPtr(1)
	} else {
		if ttl <= 0 {
			return out, InvalidField("ttl", "TTL 必须为正整数")
		}
		if ttl < caps.MinTTL || ttl > caps.MaxTTL {
			return out, InvalidField("ttl", fmt.Sprintf("TTL 需在 %d-%d 秒之间", caps.MinTTL, caps.MaxTTL))
		}
		out.TTL = intPtr(ttl)
	}

	// Field-to-type capability checks.
	if in.Priority != nil && !containsString(caps.PriorityTypes, typ) {
		return out, InvalidField("priority", fmt.Sprintf("%s 记录不支持优先级", typ))
	}
	if in.Weight != nil && typ != "SRV" && !caps.SupportsWeight {
		return out, InvalidField("weight", "当前服务商不支持记录权重")
	}
	if in.Weight != nil && typ == "SRV" && (*in.Weight < 0 || *in.Weight > 65535) {
		return out, InvalidField("weight", "权重需在 0-65535 之间")
	}
	if in.Port != nil && typ != "SRV" {
		return out, InvalidField("port", "仅 SRV 记录支持端口")
	}
	if in.Proxied != nil {
		if !caps.SupportsProxied || !containsString(caps.ProxyTypes, typ) {
			return out, InvalidField("proxied", "该记录类型不支持代理")
		}
		out.Proxied = cloneBoolPtr(in.Proxied)
	} else {
		out.Proxied = nil
	}

	remark := strings.TrimSpace(in.Remark)
	if len(remark) > 255 {
		return out, InvalidField("remark", "备注不能超过 255 个字符")
	}
	if remark != "" && !caps.SupportsRemark {
		return out, InvalidField("remark", "当前服务商不支持记录备注")
	}
	out.Remark = remark

	lineID := strings.TrimSpace(in.LineID)
	if !caps.SupportsLine || lineID == "" {
		lineID = caps.DefaultLineID
	}
	out.LineID = lineID

	return out, nil
}

// RecordFingerprint computes a stable fingerprint used for conflict detection.
func RecordFingerprint(r RemoteRecord) string {
	enabled := "0"
	if r.Enabled {
		enabled = "1"
	}
	proxied := ""
	if r.Proxied != nil {
		if *r.Proxied {
			proxied = "1"
		} else {
			proxied = "0"
		}
	}
	formatPtr := func(v *int) string {
		if v == nil {
			return ""
		}
		return fmt.Sprintf("%d", *v)
	}
	h := sha256.Sum256([]byte(strings.Join([]string{
		strings.ToLower(r.Name),
		strings.ToUpper(r.Type),
		r.Value,
		fmt.Sprintf("%d", r.TTL),
		formatPtr(r.Priority),
		formatPtr(r.Weight),
		formatPtr(r.Port),
		r.LineID,
		enabled,
		proxied,
		r.Remark,
	}, "\x1f")))
	return hex.EncodeToString(h[:])
}

// TruncateValue shortens a DNS value for audit summaries.
func TruncateValue(v string, max int) string {
	if max <= 0 {
		max = 120
	}
	v = strings.ReplaceAll(v, "\r", " ")
	v = strings.ReplaceAll(v, "\n", " ")
	if len(v) <= max {
		return v
	}
	return v[:max] + "…"
}
