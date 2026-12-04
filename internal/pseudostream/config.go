package pseudostream

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	ProviderID        = "gemini-pseudostream"
	DefaultAPIVersion = "v1beta"
	DefaultRecentSize = 20
	MaxRecentSize     = 500
)

// ModelMapping maps a host-facing model alias to an upstream Gemini model and thinking settings.
type ModelMapping struct {
	Alias               string   `json:"alias,omitempty" yaml:"alias,omitempty"`
	Name                string   `json:"name,omitempty" yaml:"name,omitempty"`
	ThinkingLevel       string   `json:"thinking_level,omitempty" yaml:"thinking_level,omitempty"`
	ThinkingLevels      []string `json:"thinking_levels,omitempty" yaml:"thinking_levels,omitempty"`
	ForceThinkingLevel  bool     `json:"force_thinking_level,omitempty" yaml:"force_thinking_level,omitempty"`
	StripThinkingBudget *bool    `json:"strip_thinking_budget,omitempty" yaml:"strip_thinking_budget,omitempty"`
	DisplayName         string   `json:"display_name,omitempty" yaml:"display_name,omitempty"`
	Description         string   `json:"description,omitempty" yaml:"description,omitempty"`
}

// EffectiveAlias returns the model ID exposed to CPA.
func (m ModelMapping) EffectiveAlias() string {
	if a := strings.TrimSpace(m.Alias); a != "" {
		return a
	}
	return strings.TrimSpace(m.Name)
}

// EffectiveUpstream returns the model name sent in the upstream Gemini URL.
func (m ModelMapping) EffectiveUpstream() string {
	if n := strings.TrimSpace(m.Name); n != "" {
		return n
	}
	return strings.TrimSpace(m.Alias)
}

// ShouldStripThinkingBudget reports whether thinkingBudget should be removed before sending upstream.
func (m ModelMapping) ShouldStripThinkingBudget() bool {
	if m.StripThinkingBudget != nil {
		return *m.StripThinkingBudget
	}
	return strings.TrimSpace(m.ThinkingLevel) != "" || len(m.ThinkingLevels) > 0
}

// PluginConfig holds plugin-level defaults loaded from CPA config.yaml.
type PluginConfig struct {
	DefaultAPIVersion string            `yaml:"default_api_version"`
	DefaultHeaders    map[string]string `yaml:"default_headers"`
	DefaultModels     []ModelMapping    `yaml:"default_models"`
	DebugLog          bool              `yaml:"debug_log"`
	RecentSize        *int              `yaml:"recent_size"`
}

// Config is the validated runtime plugin configuration.
type Config struct {
	DefaultAPIVersion string
	DefaultHeaders    map[string]string
	DefaultModels     []ModelMapping
	DebugLog          bool
	RecentSize        int
}

// DefaultConfig returns sensible plugin defaults.
func DefaultConfig() Config {
	return Config{
		DefaultAPIVersion: DefaultAPIVersion,
		RecentSize:        DefaultRecentSize,
	}
}

// ParsePluginConfig parses YAML configuration from CPA's plugins.configs section.
func ParsePluginConfig(raw []byte) (Config, error) {
	cfg := DefaultConfig()
	if len(raw) == 0 {
		return cfg, nil
	}
	var pc PluginConfig
	if err := yaml.Unmarshal(raw, &pc); err != nil {
		return cfg, fmt.Errorf("%s: parse config: %w", ProviderID, err)
	}
	if v := strings.Trim(strings.TrimSpace(pc.DefaultAPIVersion), "/"); v != "" {
		cfg.DefaultAPIVersion = v
	}
	if len(pc.DefaultHeaders) > 0 {
		cfg.DefaultHeaders = make(map[string]string, len(pc.DefaultHeaders))
		for k, v := range pc.DefaultHeaders {
			k = strings.TrimSpace(k)
			if k != "" {
				cfg.DefaultHeaders[k] = strings.TrimSpace(v)
			}
		}
	}
	cfg.DefaultModels = normalizeModelMappings(pc.DefaultModels)
	cfg.DebugLog = pc.DebugLog
	if pc.RecentSize != nil {
		if *pc.RecentSize < 0 || *pc.RecentSize > MaxRecentSize {
			return cfg, fmt.Errorf("%s: recent_size must be 0..%d, got %d", ProviderID, MaxRecentSize, *pc.RecentSize)
		}
		cfg.RecentSize = *pc.RecentSize
	}
	return cfg, nil
}

// AuthCredential represents one auth file in CPA's auth-dir with type "gemini-pseudostream".
type AuthCredential struct {
	Type       string            `json:"type"`
	Label      string            `json:"label,omitempty"`
	Priority   *int              `json:"priority,omitempty"`
	BaseURL    string            `json:"base_url"`
	APIKey     string            `json:"api_key"`
	APIVersion string            `json:"api_version,omitempty"`
	Prefix     string            `json:"prefix,omitempty"`
	ProxyURL   string            `json:"proxy_url,omitempty"`
	Disabled   bool              `json:"disabled,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Models     []ModelMapping    `json:"models,omitempty"`
}

// ParseAuthCredential parses and validates an auth file's JSON payload.
func ParseAuthCredential(raw []byte) (AuthCredential, error) {
	var cred AuthCredential
	if len(raw) == 0 {
		return cred, fmt.Errorf("empty credential payload")
	}
	if err := json.Unmarshal(raw, &cred); err != nil {
		return cred, fmt.Errorf("decode credential json: %w", err)
	}
	cred.Type = strings.ToLower(strings.TrimSpace(cred.Type))
	cred.Label = strings.TrimSpace(cred.Label)
	cred.BaseURL = strings.TrimSpace(cred.BaseURL)
	cred.APIKey = strings.TrimSpace(cred.APIKey)
	cred.APIVersion = strings.Trim(strings.TrimSpace(cred.APIVersion), "/")
	cred.Prefix = strings.Trim(strings.TrimSpace(cred.Prefix), "/")
	cred.ProxyURL = strings.TrimSpace(cred.ProxyURL)
	cred.Models = normalizeModelMappings(cred.Models)
	if len(cred.Headers) > 0 {
		cleaned := make(map[string]string, len(cred.Headers))
		for k, v := range cred.Headers {
			k = strings.TrimSpace(k)
			if k != "" {
				cleaned[k] = strings.TrimSpace(v)
			}
		}
		cred.Headers = cleaned
	}
	if cred.BaseURL == "" {
		return cred, fmt.Errorf("base_url is required")
	}
	if _, err := NormalizeBaseURL(cred.BaseURL); err != nil {
		return cred, err
	}
	if cred.APIKey == "" {
		return cred, fmt.Errorf("api_key is required")
	}
	return cred, nil
}

// EffectiveModels returns the auth's model mappings, falling back to plugin defaults.
func (c AuthCredential) EffectiveModels(cfg Config) []ModelMapping {
	if len(c.Models) > 0 {
		return c.Models
	}
	return cfg.DefaultModels
}

// EffectiveAPIVersion returns the Gemini API version path segment (e.g. "v1beta").
func (c AuthCredential) EffectiveAPIVersion(cfg Config) string {
	if v := strings.Trim(strings.TrimSpace(c.APIVersion), "/"); v != "" {
		return v
	}
	if v := strings.Trim(strings.TrimSpace(cfg.DefaultAPIVersion), "/"); v != "" {
		return v
	}
	return DefaultAPIVersion
}

// ResolvedModel holds the resolved upstream target for a requested model ID.
type ResolvedModel struct {
	RequestedModel      string
	UpstreamModel       string
	ThinkingLevel       string
	ForceThinkingLevel  bool
	StripThinkingBudget bool
}

// ResolveModel maps a requested model ID to an upstream model name and thinking directives.
func (c AuthCredential) ResolveModel(cfg Config, requested string) ResolvedModel {
	req := strings.TrimSpace(requested)
	models := c.EffectiveModels(cfg)
	for _, m := range models {
		if strings.EqualFold(m.EffectiveAlias(), req) {
			return ResolvedModel{
				RequestedModel:      req,
				UpstreamModel:       m.EffectiveUpstream(),
				ThinkingLevel:       NormalizeThinkingLevel(m.ThinkingLevel),
				ForceThinkingLevel:  m.ForceThinkingLevel,
				StripThinkingBudget: m.ShouldStripThinkingBudget(),
			}
		}
	}
	for _, m := range models {
		if strings.EqualFold(m.EffectiveUpstream(), req) {
			return ResolvedModel{
				RequestedModel:      req,
				UpstreamModel:       m.EffectiveUpstream(),
				ThinkingLevel:       NormalizeThinkingLevel(m.ThinkingLevel),
				ForceThinkingLevel:  m.ForceThinkingLevel,
				StripThinkingBudget: m.ShouldStripThinkingBudget(),
			}
		}
	}
	return ResolvedModel{
		RequestedModel: req,
		UpstreamModel:  req,
	}
}

// EndpointURL builds the normalized upstream Gemini :generateContent URL.
func (c AuthCredential) EndpointURL(cfg Config, upstreamModel string) (string, error) {
	base, err := NormalizeBaseURL(c.BaseURL)
	if err != nil {
		return "", err
	}
	ver := c.EffectiveAPIVersion(cfg)
	model := strings.TrimSpace(upstreamModel)
	if model == "" {
		return "", fmt.Errorf("upstream model is required")
	}
	return fmt.Sprintf("%s/%s/models/%s:generateContent", base, ver, url.PathEscape(model)), nil
}

// MergedHeaders constructs the outbound HTTP headers combining defaults, credential headers, and API key.
func (c AuthCredential) MergedHeaders(cfg Config) http.Header {
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	h.Set("Accept", "application/json")
	if c.APIKey != "" {
		h.Set("x-goog-api-key", c.APIKey)
	}
	for k, v := range cfg.DefaultHeaders {
		if k != "" && v != "" {
			h.Set(k, v)
		}
	}
	for k, v := range c.Headers {
		if k != "" && v != "" {
			h.Set(k, v)
		}
	}
	return h
}

// NormalizeBaseURL validates an upstream base URL and strips trailing version segments
// such as /v1beta, /v1alpha, /v1, or /models to prevent duplicated paths.
func NormalizeBaseURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("base_url is required")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid base_url %q: %w", trimmed, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || strings.TrimSpace(u.Host) == "" {
		return "", fmt.Errorf("base_url %q must include http(s) scheme and host", trimmed)
	}
	p := strings.TrimRight(u.Path, "/")
	for {
		lower := strings.ToLower(p)
		switch {
		case strings.HasSuffix(lower, "/models"):
			p = strings.TrimRight(p[:len(p)-len("/models")], "/")
		case strings.HasSuffix(lower, "/v1beta"):
			p = strings.TrimRight(p[:len(p)-len("/v1beta")], "/")
		case strings.HasSuffix(lower, "/v1alpha"):
			p = strings.TrimRight(p[:len(p)-len("/v1alpha")], "/")
		case strings.HasSuffix(lower, "/v1"):
			p = strings.TrimRight(p[:len(p)-len("/v1")], "/")
		default:
			u.Path = p
			u.RawPath = ""
			u.RawQuery = ""
			u.Fragment = ""
			return strings.TrimRight(u.String(), "/"), nil
		}
	}
}

// NormalizeThinkingLevel canonicalizes Gemini thinkingLevel strings to uppercase.
func NormalizeThinkingLevel(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "MINIMAL":
		return "MINIMAL"
	case "LOW":
		return "LOW"
	case "MEDIUM":
		return "MEDIUM"
	case "HIGH":
		return "HIGH"
	case "XHIGH":
		return "XHIGH"
	default:
		return strings.ToUpper(strings.TrimSpace(raw))
	}
}

func normalizeModelMappings(in []ModelMapping) []ModelMapping {
	if len(in) == 0 {
		return nil
	}
	out := make([]ModelMapping, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, m := range in {
		alias := m.EffectiveAlias()
		upstream := m.EffectiveUpstream()
		if alias == "" || upstream == "" {
			continue
		}
		key := strings.ToLower(alias)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		levels := make([]string, 0, len(m.ThinkingLevels))
		for _, lvl := range m.ThinkingLevels {
			if l := strings.ToLower(strings.TrimSpace(lvl)); l != "" {
				levels = append(levels, l)
			}
		}
		out = append(out, ModelMapping{
			Alias:               alias,
			Name:                upstream,
			ThinkingLevel:       NormalizeThinkingLevel(m.ThinkingLevel),
			ThinkingLevels:      levels,
			ForceThinkingLevel:  m.ForceThinkingLevel,
			StripThinkingBudget: m.StripThinkingBudget,
			DisplayName:         strings.TrimSpace(m.DisplayName),
			Description:         strings.TrimSpace(m.Description),
		})
	}
	return out
}
