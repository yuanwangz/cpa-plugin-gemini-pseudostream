package pseudostream

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	acwArg1Re = regexp.MustCompile(`var\s+arg1\s*=\s*['"]([0-9A-Fa-f]{40})['"]`)

	acwPosList = []int{
		0x0f, 0x23, 0x1d, 0x18, 0x21, 0x10, 0x01, 0x26,
		0x0a, 0x09, 0x13, 0x1f, 0x28, 0x1b, 0x16, 0x17,
		0x19, 0x0d, 0x06, 0x0b, 0x27, 0x12, 0x14, 0x08,
		0x0e, 0x15, 0x20, 0x1a, 0x02, 0x1e, 0x07, 0x04,
		0x11, 0x05, 0x03, 0x1c, 0x22, 0x25, 0x0c, 0x24,
	}
	acwMask = "3000176000856006061501533003690027800375"
)

// SolveACWChallenge detects an Aliyun ESA/WAF acw_sc__v2 JavaScript challenge
// page and computes the deterministic acw_sc__v2 cookie value.
func SolveACWChallenge(body []byte) (string, bool) {
	if len(body) == 0 || len(body) > 64*1024 {
		return "", false
	}
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" || (trimmed[0] == '{' || trimmed[0] == '[') {
		return "", false
	}
	if !strings.Contains(trimmed, "acw_sc__v2") {
		return "", false
	}
	m := acwArg1Re.FindStringSubmatch(trimmed)
	if len(m) < 2 {
		return "", false
	}
	val, ok := computeACWSCV2(m[1])
	return val, ok
}

func computeACWSCV2(arg1 string) (string, bool) {
	if len(arg1) != len(acwPosList) {
		return "", false
	}
	reordered := make([]byte, len(acwPosList))
	for i := 0; i < len(arg1); i++ {
		for j, p := range acwPosList {
			if p == i+1 {
				reordered[j] = arg1[i]
			}
		}
	}
	var b strings.Builder
	b.Grow(len(acwMask))
	for i := 0; i+1 < len(reordered) && i+1 < len(acwMask); i += 2 {
		a, okA := parseHexByte(reordered[i], reordered[i+1])
		m, okM := parseHexByte(acwMask[i], acwMask[i+1])
		if !okA || !okM {
			return "", false
		}
		fmt.Fprintf(&b, "%02x", a^m)
	}
	return b.String(), true
}

func parseHexByte(hi, lo byte) (byte, bool) {
	h, ok1 := hexNibble(hi)
	l, ok2 := hexNibble(lo)
	if !ok1 || !ok2 {
		return 0, false
	}
	return (h << 4) | l, true
}

func hexNibble(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

// ExtractSetCookies extracts name=value pairs from Set-Cookie headers.
func ExtractSetCookies(headers http.Header) map[string]string {
	out := make(map[string]string)
	for k, vals := range headers {
		if !strings.EqualFold(k, "Set-Cookie") {
			continue
		}
		for _, v := range vals {
			semi := strings.IndexByte(v, ';')
			pair := v
			if semi >= 0 {
				pair = v[:semi]
			}
			eq := strings.IndexByte(pair, '=')
			if eq <= 0 {
				continue
			}
			name := strings.TrimSpace(pair[:eq])
			val := strings.TrimSpace(pair[eq+1:])
			if name != "" {
				out[name] = val
			}
		}
	}
	return out
}

// MergeCookieHeader merges extra cookies into an existing Cookie header value.
func MergeCookieHeader(existing string, extras map[string]string) string {
	merged := make(map[string]string)
	order := make([]string, 0)
	addPair := func(k, v string) {
		if k == "" {
			return
		}
		if _, exists := merged[k]; !exists {
			order = append(order, k)
		}
		merged[k] = v
	}
	for _, part := range strings.Split(existing, ";") {
		part = strings.TrimSpace(part)
		if eq := strings.IndexByte(part, '='); eq > 0 {
			addPair(strings.TrimSpace(part[:eq]), strings.TrimSpace(part[eq+1:]))
		}
	}
	for k, v := range extras {
		addPair(strings.TrimSpace(k), strings.TrimSpace(v))
	}
	if len(order) == 0 {
		return ""
	}
	parts := make([]string, 0, len(order))
	for _, k := range order {
		parts = append(parts, k+"="+merged[k])
	}
	return strings.Join(parts, "; ")
}

type cachedHostCookies struct {
	cookies map[string]string
	expires time.Time
}

// HostCookieJar caches short-lived challenge cookies per upstream host.
type HostCookieJar struct {
	mu      sync.RWMutex
	ttl     time.Duration
	entries map[string]cachedHostCookies
}

// NewHostCookieJar creates a per-host cookie jar with the given TTL.
func NewHostCookieJar(ttl time.Duration) *HostCookieJar {
	if ttl <= 0 {
		ttl = 25 * time.Minute
	}
	return &HostCookieJar{
		ttl:     ttl,
		entries: make(map[string]cachedHostCookies),
	}
}

func hostKey(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(u.Host))
}

// Get returns a copy of non-expired cached cookies for rawURL's host.
func (j *HostCookieJar) Get(rawURL string) map[string]string {
	if j == nil {
		return nil
	}
	key := hostKey(rawURL)
	if key == "" {
		return nil
	}
	j.mu.RLock()
	entry, ok := j.entries[key]
	j.mu.RUnlock()
	if !ok || time.Now().After(entry.expires) || len(entry.cookies) == 0 {
		return nil
	}
	out := make(map[string]string, len(entry.cookies))
	for k, v := range entry.cookies {
		out[k] = v
	}
	return out
}

// Set merges and caches cookies for rawURL's host.
func (j *HostCookieJar) Set(rawURL string, cookies map[string]string) {
	if j == nil || len(cookies) == 0 {
		return
	}
	key := hostKey(rawURL)
	if key == "" {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	merged := make(map[string]string, len(cookies))
	if prev, ok := j.entries[key]; ok && time.Now().Before(prev.expires) {
		for k, v := range prev.cookies {
			merged[k] = v
		}
	}
	for k, v := range cookies {
		if k != "" {
			merged[k] = v
		}
	}
	j.entries[key] = cachedHostCookies{
		cookies: merged,
		expires: time.Now().Add(j.ttl),
	}
}
