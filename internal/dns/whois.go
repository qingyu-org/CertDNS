package dns

import (
	"context"
	"fmt"
	"io"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	whoisPort         = "43"
	whoisReadLimit    = 256 << 10
	whoisQueryTimeout = 6 * time.Second
)

var (
	whoisHostPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)

	// These hooks are variables so tests can point them at a local server.
	resolveWhoisServer = resolveWhoisServerIANA
	dialWhois          = func(ctx context.Context, server string) (net.Conn, error) {
		dialer := &net.Dialer{Timeout: 4 * time.Second}
		return dialer.DialContext(ctx, "tcp", net.JoinHostPort(server, whoisPort))
	}

	whoisCacheMu sync.Mutex
	whoisCache   = map[string]string{}
)

// fallbackWhoisServers is only used when the IANA referral lookup fails.
var fallbackWhoisServers = map[string]string{
	"com": "whois.verisign-grs.com",
	"net": "whois.verisign-grs.com",
	"org": "whois.pir.org",
	"cn":  "whois.cnnic.cn",
	"top": "whois.nic.top",
	"xyz": "whois.nic.xyz",
	"io":  "whois.nic.io",
}

var (
	whoisRegisteredKeys = map[string]bool{
		"registration time":        true,
		"registered on":            true,
		"registration date":        true,
		"registered":               true,
		"created":                  true,
		"created on":               true,
		"creation date":            true,
		"created date":             true,
		"domain registration date": true,
		"domain create date":       true,
		"record created":           true,
		"注册时间":                     true,
		"创建时间":                     true,
		"注册日期":                     true,
		"域名注册时间":                   true,
	}
	whoisExpiryKeys = map[string]bool{
		"registry expiry date":                   true,
		"registrar registration expiration date": true,
		"expiration date":                        true,
		"expiration time":                        true,
		"expiry date":                            true,
		"expire date":                            true,
		"expires on":                             true,
		"expiration":                             true,
		"paid-till":                              true,
		"到期时间":                                   true,
		"过期时间":                                   true,
		"到期日期":                                   true,
		"过期日期":                                   true,
		"域名过期时间":                                 true,
		"域名到期时间":                                 true,
	}
)

// fetchWHOISRegistration queries the authoritative WHOIS server for the
// domain's TLD and extracts registration and expiration dates. It is used as a
// fallback for registries that do not provide RDAP (for example .cn and .top).
func fetchWHOISRegistration(ctx context.Context, zoneName string) (*RegistrationInfo, error) {
	zoneName = NormalizeZoneName(zoneName)
	if zoneName == "" || !strings.Contains(zoneName, ".") {
		return nil, fmt.Errorf("empty domain")
	}
	tld := zoneName[strings.LastIndex(zoneName, ".")+1:]
	server, err := whoisServerForTLD(ctx, tld)
	if err != nil {
		return nil, err
	}
	raw, err := queryWHOIS(ctx, server, zoneName)
	if err != nil {
		return nil, err
	}
	info := parseWHOISRegistration(raw)
	if info == nil {
		return nil, fmt.Errorf("no registration dates in whois response")
	}
	now := time.Now().UTC()
	info.CheckedAt = &now
	return info, nil
}

func whoisServerForTLD(ctx context.Context, tld string) (string, error) {
	tld = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(tld), "."))
	if tld == "" {
		return "", fmt.Errorf("missing tld")
	}
	whoisCacheMu.Lock()
	if server := whoisCache[tld]; server != "" {
		whoisCacheMu.Unlock()
		return server, nil
	}
	whoisCacheMu.Unlock()

	server, err := resolveWhoisServer(ctx, tld)
	server = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(server), "."))
	if err != nil || !whoisHostPattern.MatchString(server) {
		if fallback := fallbackWhoisServers[tld]; fallback != "" {
			server, err = fallback, nil
		} else if err == nil {
			err = fmt.Errorf("invalid whois server for .%s", tld)
		}
	}
	if err != nil {
		return "", err
	}

	whoisCacheMu.Lock()
	whoisCache[tld] = server
	whoisCacheMu.Unlock()
	return server, nil
}

func resolveWhoisServerIANA(ctx context.Context, tld string) (string, error) {
	raw, err := queryWHOIS(ctx, "whois.iana.org", tld)
	if err != nil {
		return "", err
	}
	for _, rawLine := range strings.Split(raw, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "%") || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		if key != "whois" && key != "refer" {
			continue
		}
		fields := strings.Fields(value)
		if len(fields) == 0 {
			continue
		}
		server := strings.ToLower(strings.TrimSpace(fields[0]))
		if whoisHostPattern.MatchString(server) {
			return server, nil
		}
	}
	return "", fmt.Errorf("no whois server for .%s", tld)
}

func queryWHOIS(ctx context.Context, server, query string) (string, error) {
	queryCtx, cancel := context.WithTimeout(ctx, whoisQueryTimeout)
	defer cancel()
	conn, err := dialWhois(queryCtx, server)
	if err != nil {
		return "", err
	}
	defer conn.Close()

	deadline, ok := queryCtx.Deadline()
	if !ok {
		deadline = time.Now().Add(whoisQueryTimeout)
	}
	_ = conn.SetDeadline(deadline)
	stopCancel := context.AfterFunc(queryCtx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stopCancel()
	if _, err := io.WriteString(conn, strings.TrimSpace(query)+"\r\n"); err != nil {
		return "", err
	}
	raw, err := io.ReadAll(io.LimitReader(conn, whoisReadLimit))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func parseWHOISRegistration(raw string) *RegistrationInfo {
	info := &RegistrationInfo{Source: "whois"}
	for _, rawLine := range strings.Split(raw, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "%") || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = normalizeWhoisKey(key)
		value = strings.TrimSpace(value)
		if key == "" || value == "" {
			continue
		}
		if info.RegisteredAt == nil && whoisRegisteredKeys[key] {
			if ts, ok := parseWhoisTime(value); ok {
				info.RegisteredAt = &ts
			}
		}
		if info.ExpiresAt == nil && whoisExpiryKeys[key] {
			if ts, ok := parseWhoisTime(value); ok {
				info.ExpiresAt = &ts
			}
		}
		if info.RegisteredAt != nil && info.ExpiresAt != nil {
			break
		}
	}
	if info.RegisteredAt == nil && info.ExpiresAt == nil {
		return nil
	}
	return info
}

func normalizeWhoisKey(key string) string {
	return strings.Join(strings.Fields(strings.ToLower(key)), " ")
}

func parseWhoisTime(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	if idx := strings.Index(value, " ("); idx > 0 {
		value = strings.TrimSpace(value[:idx])
	}
	if idx := strings.IndexAny(value, "<\t"); idx > 0 {
		value = strings.TrimSpace(value[:idx])
	}
	value = strings.Trim(value, `"'`)
	if ts, ok := parseTimeFlexible(value); ok {
		return ts, true
	}
	layouts := []string{
		"2006/01/02 15:04:05",
		"2006/01/02 15:04",
		"2006/01/02",
		"2006.01.02 15:04:05",
		"2006.01.02",
		"02-Jan-2006 15:04:05",
		"02-Jan-2006",
		"2-Jan-2006",
		"2006-01-02 15:04:05 MST",
		"2006-01-02 15:04:05 -0700",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02T15:04:05Z0700",
		time.RFC1123,
		time.RFC1123Z,
		"02 January 2006",
		"Jan 2, 2006",
		"January 2, 2006",
	}
	for _, layout := range layouts {
		if ts, err := time.Parse(layout, value); err == nil {
			return ts.UTC(), true
		}
	}
	return time.Time{}, false
}
