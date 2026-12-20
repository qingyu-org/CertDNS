package dns

import (
	"context"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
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
	raw, err := queryWHOIS(ctx, server, whoisQueryForDomain(zoneName))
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

// whoisQueryForDomain formats the query expected by the registry WHOIS server.
// DENIC requires the display flags to return the full record syntax.
func whoisQueryForDomain(zoneName string) string {
	tld := zoneName[strings.LastIndex(zoneName, ".")+1:]
	if tld == "de" {
		return "-T dn,ace " + zoneName
	}
	return zoneName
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

var (
	whoisOffsetPattern = regexp.MustCompile(`^(?:(?:UTC|GMT)\s*)?([+-])(\d{1,2})(?::?(\d{2}))?$`)
	// Zone abbreviations commonly printed by registries. Unknown abbreviations
	// are rejected rather than letting Go's MST layout fabricate a zero offset.
	whoisZoneOffsets = map[string]int{
		"UTC": 0, "GMT": 0, "Z": 0,
		"CST": 8 * 3600, "HKT": 8 * 3600, "SGT": 8 * 3600,
		"JST": 9 * 3600, "KST": 9 * 3600,
		"EST": -5 * 3600, "EDT": -4 * 3600, "CDT": -5 * 3600,
		"PST": -8 * 3600, "PDT": -7 * 3600,
		"CET": 1 * 3600, "CEST": 2 * 3600, "BST": 1 * 3600,
	}
)

func parseWhoisZoneOffset(spec string) (int, bool) {
	spec = strings.ToUpper(strings.TrimSpace(spec))
	if spec == "" {
		return 0, false
	}
	if offset, ok := whoisZoneOffsets[spec]; ok {
		return offset, true
	}
	match := whoisOffsetPattern.FindStringSubmatch(spec)
	if match == nil {
		return 0, false
	}
	hours, _ := strconv.Atoi(match[2])
	minutes := 0
	if match[3] != "" {
		minutes, _ = strconv.Atoi(match[3])
	}
	if hours > 14 || minutes > 59 || (hours == 14 && minutes > 0) {
		return 0, false
	}
	offset := hours*3600 + minutes*60
	if match[1] == "-" {
		offset = -offset
	}
	return offset, true
}

func parseWhoisBaseTime(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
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
		"2006-01-02 15:04:05 -0700",
		"2006-01-02 15:04:05 -07:00",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02T15:04:05Z0700",
		"Mon, 02 Jan 2006 15:04:05",
		"Mon, 2 Jan 2006 15:04:05",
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

func applyWhoisOffset(ts time.Time, offsetSeconds int) time.Time {
	return ts.Add(-time.Duration(offsetSeconds) * time.Second).UTC()
}

func parseWhoisTime(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	// A trailing parenthetical may carry the registry's timezone, e.g.
	// "2028-04-26 15:16:23 (UTC+8)". Preserve recognized offsets and only
	// discard ordinary comments.
	if strings.HasSuffix(value, ")") {
		if idx := strings.LastIndex(value, "("); idx > 0 {
			inside := strings.TrimSpace(value[idx+1 : len(value)-1])
			base := strings.TrimSpace(value[:idx])
			if offset, ok := parseWhoisZoneOffset(inside); ok {
				if ts, ok := parseWhoisBaseTime(base); ok {
					return applyWhoisOffset(ts, offset), true
				}
				return time.Time{}, false
			}
			value = base
		}
	}
	if idx := strings.IndexAny(value, "<	"); idx > 0 {
		value = strings.TrimSpace(value[:idx])
	}
	value = strings.Trim(value, `"'`)

	// Handle a trailing zone token separated by whitespace, such as
	// "UTC+8", "+0800", "+08:00", "UTC" or "CST".
	if idx := strings.LastIndexAny(value, " 	"); idx > 0 {
		tail := value[idx+1:]
		if offset, ok := parseWhoisZoneOffset(tail); ok {
			if ts, ok := parseWhoisBaseTime(strings.TrimSpace(value[:idx])); ok {
				return applyWhoisOffset(ts, offset), true
			}
		}
	}

	if ts, ok := parseWhoisBaseTime(value); ok {
		return ts, true
	}
	if idx := strings.Index(value, " ("); idx > 0 {
		if ts, ok := parseWhoisBaseTime(strings.TrimSpace(value[:idx])); ok {
			return ts, true
		}
	}
	return time.Time{}, false
}
