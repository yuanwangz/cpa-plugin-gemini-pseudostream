package pseudostream

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// CredentialSummary is the redacted view of a gemini-pseudostream auth file returned to the management UI.
type CredentialSummary struct {
	AuthIndex     string            `json:"auth_index,omitempty"`
	FileName      string            `json:"file_name"`
	Label         string            `json:"label,omitempty"`
	Priority      *int              `json:"priority,omitempty"`
	BaseURL       string            `json:"base_url"`
	APIVersion    string            `json:"api_version,omitempty"`
	Prefix        string            `json:"prefix,omitempty"`
	ProxyURL      string            `json:"proxy_url,omitempty"`
	Disabled      bool              `json:"disabled"`
	Status        string            `json:"status,omitempty"`
	StatusMessage string            `json:"status_message,omitempty"`
	HasAPIKey     bool              `json:"has_api_key"`
	APIKeyMasked  string            `json:"api_key_masked,omitempty"`
	Headers       map[string]string `json:"headers,omitempty"`
	Models        []ModelMapping    `json:"models,omitempty"`
	Success       int64             `json:"success"`
	Failed        int64             `json:"failed"`
}

// CredentialSaveInput is the payload accepted when creating or updating a credential from the management UI.
type CredentialSaveInput struct {
	FileName   string            `json:"file_name,omitempty"`
	Create     bool              `json:"create,omitempty"`
	Label      string            `json:"label,omitempty"`
	Priority   *int              `json:"priority,omitempty"`
	BaseURL    string            `json:"base_url"`
	APIKey     string            `json:"api_key,omitempty"`
	APIVersion string            `json:"api_version,omitempty"`
	Prefix     string            `json:"prefix,omitempty"`
	ProxyURL   string            `json:"proxy_url,omitempty"`
	Disabled   bool              `json:"disabled,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Models     []ModelMapping    `json:"models,omitempty"`
}

// MaskAPIKey returns a redacted representation of an API key safe to display in UI lists.
func MaskAPIKey(raw string) string {
	key := strings.TrimSpace(raw)
	if key == "" {
		return ""
	}
	runes := []rune(key)
	if len(runes) <= 8 {
		return "***"
	}
	head := 6
	if len(runes) <= 12 {
		head = 3
	}
	return string(runes[:head]) + "***" + string(runes[len(runes)-4:])
}

// SummarizeCredential converts a raw auth JSON document into a redacted CredentialSummary.
func SummarizeCredential(fileName, authIndex string, raw []byte) (CredentialSummary, error) {
	cred, err := ParseAuthCredential(raw)
	if err != nil {
		return CredentialSummary{}, err
	}
	if cred.Type != "" && cred.Type != ProviderID {
		return CredentialSummary{}, fmt.Errorf("credential %s belongs to provider %q, not %q", fileName, cred.Type, ProviderID)
	}
	cleanBase, _ := NormalizeBaseURL(cred.BaseURL)
	if cleanBase == "" {
		cleanBase = cred.BaseURL
	}
	return CredentialSummary{
		AuthIndex:    strings.TrimSpace(authIndex),
		FileName:     filepath.Base(strings.TrimSpace(fileName)),
		Label:        cred.Label,
		Priority:     cred.Priority,
		BaseURL:      cleanBase,
		APIVersion:   cred.APIVersion,
		Prefix:       cred.Prefix,
		ProxyURL:     cred.ProxyURL,
		Disabled:     cred.Disabled,
		HasAPIKey:    cred.APIKey != "",
		APIKeyMasked: MaskAPIKey(cred.APIKey),
		Headers:      cred.Headers,
		Models:       cred.Models,
	}, nil
}

// SanitizeCredentialFileName validates or derives a safe .json file name for a credential.
func SanitizeCredentialFileName(fileName, label string) (string, error) {
	name := strings.TrimSpace(fileName)
	if name == "" {
		slug := slugifyName(label)
		if slug == "" {
			slug = fmt.Sprintf("%d", time.Now().Unix())
		}
		name = ProviderID + "-" + slug + ".json"
	}
	if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return "", fmt.Errorf("invalid file_name %q: path separators are not allowed", fileName)
	}
	if !strings.HasSuffix(strings.ToLower(name), ".json") {
		name += ".json"
	}
	base := strings.TrimSuffix(name, name[len(name)-5:])
	if base == "" || base == "." || base == ".." {
		return "", fmt.Errorf("invalid file_name %q", fileName)
	}
	for _, r := range base {
		if !isSafeFileRune(r) {
			return "", fmt.Errorf("invalid file_name %q: only letters, digits, '.', '_' and '-' are allowed", fileName)
		}
	}
	if len(name) > 128 {
		return "", fmt.Errorf("file_name is too long (max 128 chars)")
	}
	return name, nil
}

// BuildCredentialJSON validates input, merges with existingRaw (preserving unknown fields
// and retaining the existing api_key when input.APIKey is omitted), and returns formatted JSON.
func BuildCredentialJSON(input CredentialSaveInput, existingRaw []byte) ([]byte, error) {
	merged := make(map[string]any)
	var existingKey string

	if len(existingRaw) > 0 {
		if err := json.Unmarshal(existingRaw, &merged); err != nil {
			return nil, fmt.Errorf("decode existing credential: %w", err)
		}
		if t, _ := merged["type"].(string); strings.TrimSpace(t) != "" && !strings.EqualFold(strings.TrimSpace(t), ProviderID) {
			return nil, fmt.Errorf("refusing to overwrite credential of provider %q", t)
		}
		if k, _ := merged["api_key"].(string); strings.TrimSpace(k) != "" {
			existingKey = strings.TrimSpace(k)
		}
	}

	baseURL, err := NormalizeBaseURL(input.BaseURL)
	if err != nil {
		return nil, err
	}
	apiKey := strings.TrimSpace(input.APIKey)
	if apiKey == "" {
		apiKey = existingKey
	}
	if apiKey == "" {
		return nil, fmt.Errorf("api_key is required")
	}

	merged["type"] = ProviderID
	merged["base_url"] = baseURL
	merged["api_key"] = apiKey

	setOrDeleteString(merged, "label", strings.TrimSpace(input.Label))
	setOrDeleteString(merged, "api_version", strings.Trim(strings.TrimSpace(input.APIVersion), "/"))
	setOrDeleteString(merged, "prefix", strings.Trim(strings.TrimSpace(input.Prefix), "/"))
	setOrDeleteString(merged, "proxy_url", strings.TrimSpace(input.ProxyURL))

	if input.Priority != nil {
		merged["priority"] = *input.Priority
	} else {
		delete(merged, "priority")
	}

	if input.Disabled {
		merged["disabled"] = true
	} else {
		delete(merged, "disabled")
	}

	cleanedHeaders := make(map[string]string)
	for k, v := range input.Headers {
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "" && v != "" {
			cleanedHeaders[k] = v
		}
	}
	if len(cleanedHeaders) > 0 {
		merged["headers"] = cleanedHeaders
	} else {
		delete(merged, "headers")
	}

	models := normalizeModelMappings(input.Models)
	if len(models) > 0 {
		merged["models"] = models
	} else {
		delete(merged, "models")
	}

	out, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode credential json: %w", err)
	}
	if _, err := ParseAuthCredential(out); err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

func setOrDeleteString(m map[string]any, key, val string) {
	if val != "" {
		m[key] = val
	} else {
		delete(m, key)
	}
}

func isSafeFileRune(r rune) bool {
	return (r >= 'a' && r <= 'z') ||
		(r >= 'A' && r <= 'Z') ||
		(r >= '0' && r <= '9') ||
		r == '-' || r == '_' || r == '.'
}

func slugifyName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || unicode.IsSpace(r):
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
		if b.Len() >= 48 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}
