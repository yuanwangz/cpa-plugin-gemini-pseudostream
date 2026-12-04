package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/yuanwangz/cpa-plugin-gemini-pseudostream/internal/pseudostream"
	"github.com/yuanwangz/cpa-plugin-gemini-pseudostream/internal/recent"
)

var history = recent.New(pseudostream.DefaultRecentSize)

var (
	recentAPIPath      atomic.Pointer[string]
	credentialsAPIPath atomic.Pointer[string]
)

const (
	credentialsResource = "/credentials"
	recentResource      = "/recent"

	hostAuthListMethod = "host.auth.list"
	hostAuthGetMethod  = "host.auth.get"
	hostAuthSaveMethod = "host.auth.save"
)

type managementRegistration struct {
	BasePath         string
	ResourceBasePath string
}

type managementRoute struct {
	Method      string
	Path        string
	Menu        string `json:",omitempty"`
	Description string `json:",omitempty"`
}

type managementRequest struct {
	Method         string
	Path           string
	Headers        http.Header
	Query          url.Values
	Body           []byte
	HostCallbackID string `json:"host_callback_id,omitempty"`
}

type managementResponse struct {
	StatusCode int
	Headers    http.Header
	Body       []byte
}

type hostAuthFileEntry struct {
	ID            string `json:"id,omitempty"`
	AuthIndex     string `json:"auth_index,omitempty"`
	Name          string `json:"name"`
	Type          string `json:"type,omitempty"`
	Provider      string `json:"provider,omitempty"`
	Label         string `json:"label,omitempty"`
	Status        string `json:"status,omitempty"`
	StatusMessage string `json:"status_message,omitempty"`
	Disabled      bool   `json:"disabled,omitempty"`
	RuntimeOnly   bool   `json:"runtime_only,omitempty"`
	Priority      int    `json:"priority,omitempty"`
	BaseURL       string `json:"base_url,omitempty"`
	Success       int64  `json:"success,omitempty"`
	Failed        int64  `json:"failed,omitempty"`
}

type hostAuthListResponse struct {
	Files []hostAuthFileEntry `json:"files"`
}

type hostAuthGetRequest struct {
	AuthIndex string `json:"auth_index"`
}

type hostAuthGetResponse struct {
	AuthIndex string          `json:"auth_index"`
	Name      string          `json:"name,omitempty"`
	Path      string          `json:"path,omitempty"`
	JSON      json.RawMessage `json:"json"`
}

type hostAuthSaveRequest struct {
	Name string          `json:"name"`
	JSON json.RawMessage `json:"json"`
}

type hostAuthSaveResponse struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func registerManagement(raw []byte) []byte {
	var req managementRegistration
	_ = json.Unmarshal(raw, &req)
	base := strings.TrimRight(req.BasePath, "/")
	if base == "" {
		base = "/v0/management"
	}
	recentAPI := base + "/" + pluginName + recentResource
	credsAPI := base + "/" + pluginName + credentialsResource
	recentAPIPath.Store(&recentAPI)
	credentialsAPIPath.Store(&credsAPI)
	return okEnvelope(map[string]any{
		"routes": []managementRoute{
			{Method: http.MethodGet, Path: recentAPI},
			{Method: http.MethodGet, Path: credsAPI},
			{Method: http.MethodPost, Path: credsAPI},
		},
		"resources": []managementRoute{
			{
				Path:        credentialsResource,
				Menu:        "Gemini 伪流式 · 凭证管理",
				Description: "新增、编辑、复制、启停或删除多个 Gemini 伪流式上游凭证（API Key、优先级、请求头与模型映射），以及查看最近请求记录。",
			},
		},
	})
}

func handleManagement(raw []byte) []byte {
	var req managementRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return errorEnvelope("invalid_request", err.Error(), http.StatusBadRequest)
	}
	path := strings.TrimRight(req.Path, "/")
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}

	recentAPI := loadStringPtr(&recentAPIPath, "/v0/management/"+pluginName+recentResource)
	credsAPI := loadStringPtr(&credentialsAPIPath, "/v0/management/"+pluginName+credentialsResource)

	switch {
	case path == recentAPI:
		if method != http.MethodGet {
			return jsonMgmtError(http.StatusMethodNotAllowed, "method not allowed")
		}
		return jsonMgmtResponse(http.StatusOK, map[string]any{
			"size":    history.Size(),
			"records": history.List(),
		})

	case path == credsAPI:
		switch method {
		case http.MethodGet:
			return handleListCredentials()
		case http.MethodPost:
			return handleSaveCredential(req.Body)
		default:
			return jsonMgmtError(http.StatusMethodNotAllowed, "method not allowed")
		}

	case strings.HasSuffix(path, credentialsResource):
		if method != http.MethodGet {
			return okEnvelope(managementResponse{StatusCode: http.StatusMethodNotAllowed})
		}
		return okEnvelope(managementResponse{
			StatusCode: http.StatusOK,
			Headers:    http.Header{"Content-Type": {"text/html; charset=utf-8"}, "Cache-Control": {"no-store"}},
			Body:       recent.PanelPage(credsAPI, recentAPI, "credentials"),
		})

	case strings.HasSuffix(path, recentResource):
		if method != http.MethodGet {
			return okEnvelope(managementResponse{StatusCode: http.StatusMethodNotAllowed})
		}
		return okEnvelope(managementResponse{
			StatusCode: http.StatusOK,
			Headers:    http.Header{"Content-Type": {"text/html; charset=utf-8"}, "Cache-Control": {"no-store"}},
			Body:       recent.PanelPage(credsAPI, recentAPI, "recent"),
		})
	}

	return okEnvelope(managementResponse{StatusCode: http.StatusNotFound})
}

func handleListCredentials() []byte {
	entries, err := callHostAuthList()
	if err != nil {
		return jsonMgmtError(http.StatusBadGateway, "failed to list auth files: "+err.Error())
	}

	items := make([]pseudostream.CredentialSummary, 0)
	for _, entry := range entries {
		if !isOurAuthEntry(entry) {
			continue
		}
		fileName := entryFileName(entry)
		var item pseudostream.CredentialSummary
		loaded := false
		if strings.TrimSpace(entry.AuthIndex) != "" {
			if rawResp, errGet := callHostAuthGet(entry.AuthIndex); errGet == nil && len(rawResp.JSON) > 0 {
				if sum, errSum := pseudostream.SummarizeCredential(fileName, entry.AuthIndex, rawResp.JSON); errSum == nil {
					item = sum
					loaded = true
				}
			}
		}
		if !loaded {
			p := entry.Priority
			item = pseudostream.CredentialSummary{
				AuthIndex: entry.AuthIndex,
				FileName:  fileName,
				Label:     entry.Label,
				Priority:  &p,
				BaseURL:   entry.BaseURL,
				Disabled:  entry.Disabled,
			}
		}
		item.Status = entry.Status
		item.StatusMessage = entry.StatusMessage
		item.Disabled = entry.Disabled
		item.Success = entry.Success
		item.Failed = entry.Failed
		items = append(items, item)
	}

	sort.Slice(items, func(i, j int) bool {
		pi, pj := 0, 0
		if items[i].Priority != nil {
			pi = *items[i].Priority
		}
		if items[j].Priority != nil {
			pj = *items[j].Priority
		}
		if pi != pj {
			return pi > pj
		}
		return items[i].FileName < items[j].FileName
	})

	return jsonMgmtResponse(http.StatusOK, map[string]any{
		"provider":    providerID,
		"credentials": items,
	})
}

func handleSaveCredential(body []byte) []byte {
	if len(body) == 0 {
		return jsonMgmtError(http.StatusBadRequest, "request body is required")
	}
	var input pseudostream.CredentialSaveInput
	if err := json.Unmarshal(body, &input); err != nil {
		return jsonMgmtError(http.StatusBadRequest, "invalid json payload: "+err.Error())
	}
	fileName, err := pseudostream.SanitizeCredentialFileName(input.FileName, input.Label)
	if err != nil {
		return jsonMgmtError(http.StatusBadRequest, err.Error())
	}

	entries, err := callHostAuthList()
	if err != nil {
		return jsonMgmtError(http.StatusBadGateway, "failed to inspect existing auth files: "+err.Error())
	}

	var existingEntry *hostAuthFileEntry
	for i := range entries {
		if strings.EqualFold(entryFileName(entries[i]), fileName) {
			existingEntry = &entries[i]
			break
		}
	}

	var existingRaw []byte
	if existingEntry != nil {
		if !isOurAuthEntry(*existingEntry) {
			return jsonMgmtError(http.StatusForbidden, fmt.Sprintf("auth file %q belongs to another provider (%s) and cannot be modified here", fileName, existingEntry.Provider))
		}
		if input.Create {
			return jsonMgmtError(http.StatusConflict, fmt.Sprintf("凭证文件 %q 已存在，请更换名称或在列表中编辑该凭证", fileName))
		}
		if strings.TrimSpace(existingEntry.AuthIndex) != "" {
			got, errGet := callHostAuthGet(existingEntry.AuthIndex)
			if errGet != nil {
				return jsonMgmtError(http.StatusBadGateway, "failed to load existing credential: "+errGet.Error())
			}
			existingRaw = got.JSON
		}
	}

	payload, err := pseudostream.BuildCredentialJSON(input, existingRaw)
	if err != nil {
		return jsonMgmtError(http.StatusBadRequest, err.Error())
	}

	saved, err := callHostAuthSave(fileName, payload)
	if err != nil {
		return jsonMgmtError(http.StatusBadGateway, "failed to save auth file: "+err.Error())
	}

	authIndex := ""
	if existingEntry != nil {
		authIndex = existingEntry.AuthIndex
	}
	summary, _ := pseudostream.SummarizeCredential(saved.Name, authIndex, payload)
	return jsonMgmtResponse(http.StatusOK, map[string]any{
		"status":     "ok",
		"file_name":  saved.Name,
		"credential": summary,
	})
}

func isOurAuthEntry(entry hostAuthFileEntry) bool {
	return strings.EqualFold(strings.TrimSpace(entry.Provider), providerID) ||
		strings.EqualFold(strings.TrimSpace(entry.Type), providerID)
}

func entryFileName(entry hostAuthFileEntry) string {
	if n := strings.TrimSpace(entry.Name); n != "" {
		return filepath.Base(n)
	}
	return filepath.Base(strings.TrimSpace(entry.ID))
}

func loadStringPtr(p *atomic.Pointer[string], fallback string) string {
	if v := p.Load(); v != nil && *v != "" {
		return *v
	}
	return fallback
}

func jsonMgmtResponse(status int, v any) []byte {
	body, _ := json.Marshal(v)
	return okEnvelope(managementResponse{
		StatusCode: status,
		Headers: http.Header{
			"Content-Type":  {"application/json; charset=utf-8"},
			"Cache-Control": {"no-store"},
		},
		Body: body,
	})
}

func jsonMgmtError(status int, message string) []byte {
	return jsonMgmtResponse(status, map[string]string{"error": message})
}

func callHostAuthList() ([]hostAuthFileEntry, error) {
	raw, err := callHost(hostAuthListMethod, map[string]any{})
	if err != nil {
		return nil, err
	}
	var resp hostAuthListResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decode %s: %w", hostAuthListMethod, err)
	}
	return resp.Files, nil
}

func callHostAuthGet(authIndex string) (hostAuthGetResponse, error) {
	raw, err := callHost(hostAuthGetMethod, hostAuthGetRequest{AuthIndex: authIndex})
	if err != nil {
		return hostAuthGetResponse{}, err
	}
	var resp hostAuthGetResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return hostAuthGetResponse{}, fmt.Errorf("decode %s: %w", hostAuthGetMethod, err)
	}
	return resp, nil
}

func callHostAuthSave(name string, payload []byte) (hostAuthSaveResponse, error) {
	raw, err := callHost(hostAuthSaveMethod, hostAuthSaveRequest{
		Name: name,
		JSON: json.RawMessage(payload),
	})
	if err != nil {
		return hostAuthSaveResponse{}, err
	}
	var resp hostAuthSaveResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return hostAuthSaveResponse{}, fmt.Errorf("decode %s: %w", hostAuthSaveMethod, err)
	}
	return resp, nil
}
