package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/yuanwangz/cpa-plugin-gemini-pseudostream/internal/pseudostream"
	"github.com/yuanwangz/cpa-plugin-gemini-pseudostream/internal/recent"
)

var history = recent.New(pseudostream.DefaultRecentSize)

var recentAPIPath atomic.Pointer[string]

const recentResource = "/recent"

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
	Method string
	Path   string
}

type managementResponse struct {
	StatusCode int
	Headers    http.Header
	Body       []byte
}

func registerManagement(raw []byte) []byte {
	var req managementRegistration
	_ = json.Unmarshal(raw, &req)
	base := strings.TrimRight(req.BasePath, "/")
	if base == "" {
		base = "/v0/management"
	}
	api := base + "/" + pluginName + recentResource
	recentAPIPath.Store(&api)
	return okEnvelope(map[string]any{
		"routes": []managementRoute{{Method: http.MethodGet, Path: api}},
		"resources": []managementRoute{{
			Path:        recentResource,
			Menu:        "Gemini 伪流式 · 最近请求",
			Description: "最近经过 Gemini 伪流式渠道的请求元数据（模型映射、状态码、耗时），仅内存保留，不记录正文。",
		}},
	})
}

func handleManagement(raw []byte) []byte {
	var req managementRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return errorEnvelope("invalid_request", err.Error(), http.StatusBadRequest)
	}
	if req.Method != "" && !strings.EqualFold(req.Method, http.MethodGet) {
		return okEnvelope(managementResponse{StatusCode: http.StatusMethodNotAllowed})
	}
	path := strings.TrimRight(req.Path, "/")
	api := ""
	if p := recentAPIPath.Load(); p != nil {
		api = *p
	}
	switch {
	case api != "" && path == api:
		body, _ := json.Marshal(map[string]any{"size": history.Size(), "records": history.List()})
		return okEnvelope(managementResponse{
			StatusCode: http.StatusOK,
			Headers:    http.Header{"Content-Type": {"application/json; charset=utf-8"}, "Cache-Control": {"no-store"}},
			Body:       body,
		})
	case strings.HasSuffix(path, recentResource):
		if api == "" {
			api = "/v0/management/" + pluginName + recentResource
		}
		return okEnvelope(managementResponse{
			StatusCode: http.StatusOK,
			Headers:    http.Header{"Content-Type": {"text/html; charset=utf-8"}, "Cache-Control": {"no-store"}},
			Body:       recent.Page(api),
		})
	}
	return okEnvelope(managementResponse{StatusCode: http.StatusNotFound})
}
