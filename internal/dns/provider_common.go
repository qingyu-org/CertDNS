package dns

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// checkContext converts an already-cancelled context into a provider error.
func checkContext(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return &ProviderError{Key: "DNS_PROVIDER_TIMEOUT", Message: "请求超时", HTTPStatus: 504, Retryable: true, Cause: err}
		}
		return &ProviderError{Key: "DNS_PROVIDER_UNAVAILABLE", Message: "请求已取消", HTTPStatus: 502, Retryable: true, Cause: err}
	}
	return nil
}

// providerTransportError maps client/transport failures for a provider label.
func providerTransportError(err error, label string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &ProviderError{Key: "DNS_PROVIDER_TIMEOUT", Message: label + "响应超时", HTTPStatus: 504, Retryable: true, Cause: err}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &ProviderError{Key: "DNS_PROVIDER_TIMEOUT", Message: label + "响应超时", HTTPStatus: 504, Retryable: true, Cause: err}
	}
	return &ProviderError{Key: "DNS_PROVIDER_UNAVAILABLE", Message: "无法连接" + label, HTTPStatus: 502, Retryable: true, Cause: err}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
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

// resolveLineName returns a human-readable line name. Provider APIs sometimes
// echo the raw line ID in the name field; prefer the mapped display name in
// that case so records never display internal IDs such as "default_view".
func resolveLineName(lineID, lineName string, lineNames map[string]string) string {
	lineID = strings.TrimSpace(lineID)
	lineName = strings.TrimSpace(lineName)
	if mapped := lineNames[lineID]; mapped != "" && (lineName == "" || strings.EqualFold(lineName, lineID)) {
		return mapped
	}
	if lineName != "" {
		return lineName
	}
	if mapped := lineNames[lineID]; mapped != "" {
		return mapped
	}
	return lineID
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
