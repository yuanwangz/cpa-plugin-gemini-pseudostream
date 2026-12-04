package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
	"github.com/yuanwangz/cpa-plugin-gemini-pseudostream/internal/pseudostream"
	"github.com/yuanwangz/cpa-plugin-gemini-pseudostream/internal/recent"
)

// pluginVersion is overridden at release build time: -ldflags "-X main.pluginVersion=<ver>".
var pluginVersion = "0.1.1"

const (
	pluginName = pseudostream.ProviderID
	providerID = pseudostream.ProviderID
)

var executorFormats = []string{"gemini"}

var current atomic.Pointer[pseudostream.Config]
var wafCookies = pseudostream.NewHostCookieJar(25 * time.Minute)

func loadConfig() pseudostream.Config {
	if c := current.Load(); c != nil {
		return *c
	}
	return pseudostream.DefaultConfig()
}

type lifecycleRequest struct {
	ConfigYAML []byte `json:"config_yaml"`
}

type registration struct {
	SchemaVersion uint32             `json:"schema_version"`
	Metadata      pluginapi.Metadata `json:"metadata"`
	Capabilities  capabilities       `json:"capabilities"`
}

type capabilities struct {
	AuthProvider          bool     `json:"auth_provider"`
	ModelProvider         bool     `json:"model_provider"`
	Executor              bool     `json:"executor"`
	ExecutorModelScope    string   `json:"executor_model_scope"`
	ExecutorInputFormats  []string `json:"executor_input_formats"`
	ExecutorOutputFormats []string `json:"executor_output_formats"`
	ManagementAPI         bool     `json:"management_api"`
}

type rpcExecutorRequest struct {
	pluginapi.ExecutorRequest
	StreamID       string `json:"stream_id,omitempty"`
	HostCallbackID string `json:"host_callback_id,omitempty"`
}

type rpcExecutorStreamResponse struct {
	Headers http.Header                     `json:"headers,omitempty"`
	Chunks  []pluginapi.ExecutorStreamChunk `json:"chunks,omitempty"`
}

type hostHTTPDoRequest struct {
	HostCallbackID string      `json:"host_callback_id,omitempty"`
	Method         string      `json:"method,omitempty"`
	URL            string      `json:"url,omitempty"`
	Headers        http.Header `json:"headers,omitempty"`
	Body           []byte      `json:"body,omitempty"`
}

func handleMethod(method string, req []byte) []byte {
	switch method {
	case pluginabi.MethodPluginRegister, pluginabi.MethodPluginReconfigure:
		var lr lifecycleRequest
		if len(req) > 0 {
			if err := json.Unmarshal(req, &lr); err != nil {
				return errorEnvelope("invalid_request", err.Error(), 0)
			}
		}
		cfg, err := pseudostream.ParsePluginConfig(lr.ConfigYAML)
		if err != nil {
			return errorEnvelope("invalid_config", err.Error(), 0)
		}
		current.Store(&cfg)
		history.Resize(cfg.RecentSize)
		return okEnvelope(buildRegistration())
	case pluginabi.MethodPluginShutdown, pluginabi.MethodPluginQuiesce:
		return okEnvelope(struct{}{})

	// AuthProvider
	case pluginabi.MethodAuthIdentifier:
		return okEnvelope(map[string]any{
			"identifier": providerID,
		})
	case pluginabi.MethodAuthParse:
		return parseAuth(req)
	case pluginabi.MethodAuthRefresh:
		return refreshAuth(req)
	case pluginabi.MethodAuthLoginStart, pluginabi.MethodAuthLoginPoll:
		return errorEnvelope(pseudostream.ErrorCodeNotImplemented, "API-key auth files are configured directly in auth-dir", http.StatusNotImplemented)

	// ModelProvider
	case pluginabi.MethodModelStatic:
		return okEnvelope(pluginapi.ModelResponse{Provider: providerID})
	case pluginabi.MethodModelForAuth:
		return modelsForAuth(req)

	// ProviderExecutor
	case pluginabi.MethodExecutorIdentifier:
		return okEnvelope(map[string]string{"identifier": providerID})
	case pluginabi.MethodExecutorExecute:
		return execute(req, false)
	case pluginabi.MethodExecutorExecuteStream:
		return execute(req, true)
	case pluginabi.MethodExecutorCountTokens:
		return errorEnvelope(pseudostream.ErrorCodeNotImplemented, "count_tokens is not supported by gemini-pseudostream", http.StatusNotImplemented)

	// ManagementAPI
	case pluginabi.MethodManagementRegister:
		return registerManagement(req)
	case pluginabi.MethodManagementHandle:
		return handleManagement(req)
	}
	return errorEnvelope("unknown_method", "unknown method: "+method, 0)
}

func buildRegistration() registration {
	return registration{
		SchemaVersion: pluginabi.SchemaVersion,
		Metadata: pluginapi.Metadata{
			Name:             pluginName,
			Version:          pluginVersion,
			Author:           "yuanwangz",
			GitHubRepository: "https://github.com/yuanwangz/cpa-plugin-gemini-pseudostream",
			ConfigFields: []pluginapi.ConfigField{
				{Name: "default_api_version", Type: pluginapi.ConfigFieldTypeString, Default: pseudostream.DefaultAPIVersion, Description: "默认 Gemini API 版本路径段（如 v1beta）。单个认证文件可通过 api_version 覆盖。"},
				{Name: "default_headers", Type: pluginapi.ConfigFieldTypeObject, Default: map[string]string{}, Description: "全局默认上游请求头（如自定义 User-Agent 伪装）。单个认证文件的 headers 同名键会覆盖此处。"},
				{Name: "default_models", Type: pluginapi.ConfigFieldTypeArray, Default: []any{}, Description: "当认证文件未显式配置 models 时使用的默认模型别名映射表。"},
				{Name: "debug_log", Type: pluginapi.ConfigFieldTypeBoolean, Default: false, Description: "每次伪流式请求写一行摘要日志（模型映射、状态码、耗时），从不记录请求和回复正文。"},
				{Name: "recent_size", Type: pluginapi.ConfigFieldTypeInteger, Default: pseudostream.DefaultRecentSize, Description: "在内存里保留最近多少条伪流式请求记录供管理页面查看（0 = 关闭，最多 500）。"},
			},
		},
		Capabilities: capabilities{
			AuthProvider:          true,
			ModelProvider:         true,
			Executor:              true,
			ExecutorModelScope:    string(pluginapi.ExecutorModelScopeOAuth),
			ExecutorInputFormats:  executorFormats,
			ExecutorOutputFormats: executorFormats,
			ManagementAPI:         true,
		},
	}
}

func logf(cfg pseudostream.Config, level, msg string, fields map[string]any) {
	if !cfg.DebugLog && level != "warn" {
		return
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(pluginName)
	b.WriteString(": ")
	b.WriteString(msg)
	for _, k := range keys {
		fmt.Fprintf(&b, " %s=%v", k, fields[k])
	}
	_, _ = callHost(pluginabi.MethodHostLog, map[string]any{"level": level, "message": b.String()})
}

// ---------- AuthProvider ----------

func parseAuth(raw []byte) []byte {
	var req pluginapi.AuthParseRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return errorEnvelope("invalid_request", err.Error(), http.StatusBadRequest)
	}

	var meta map[string]any
	if len(req.RawJSON) > 0 {
		_ = json.Unmarshal(req.RawJSON, &meta)
	}
	fileType := strings.ToLower(strings.TrimSpace(req.Provider))
	if t, ok := meta["type"].(string); ok && strings.TrimSpace(t) != "" {
		fileType = strings.ToLower(strings.TrimSpace(t))
	}
	if fileType != providerID {
		return okEnvelope(pluginapi.AuthParseResponse{Handled: false})
	}

	cred, err := pseudostream.ParseAuthCredential(req.RawJSON)
	if err != nil {
		return errorEnvelope("invalid_auth", fmt.Sprintf("%s auth file %s: %v", providerID, req.FileName, err), http.StatusBadRequest)
	}
	cleanBase, _ := pseudostream.NormalizeBaseURL(cred.BaseURL)
	label := cred.Label
	if label == "" {
		label = req.FileName
	}
	if meta == nil {
		meta = map[string]any{}
	}
	meta["type"] = providerID

	authData := pluginapi.AuthData{
		Provider:    providerID,
		ID:          req.FileName,
		FileName:    req.FileName,
		Label:       label,
		Prefix:      cred.Prefix,
		ProxyURL:    cred.ProxyURL,
		Disabled:    cred.Disabled,
		StorageJSON: req.RawJSON,
		Metadata:    meta,
		Attributes: map[string]string{
			"upstream_base_url": cleanBase,
		},
	}
	return okEnvelope(pluginapi.AuthParseResponse{
		Handled: true,
		Auth:    authData,
	})
}

func refreshAuth(raw []byte) []byte {
	var req pluginapi.AuthRefreshRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return errorEnvelope("invalid_request", err.Error(), http.StatusBadRequest)
	}
	return okEnvelope(pluginapi.AuthRefreshResponse{
		Auth: pluginapi.AuthData{
			Provider:    providerID,
			ID:          req.AuthID,
			StorageJSON: req.StorageJSON,
			Metadata:    req.Metadata,
			Attributes:  req.Attributes,
		},
	})
}

// ---------- ModelProvider ----------

func modelsForAuth(raw []byte) []byte {
	var req pluginapi.AuthModelRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return errorEnvelope("invalid_request", err.Error(), http.StatusBadRequest)
	}
	cfg := loadConfig()
	cred, err := loadCredentialFromPayload(req.StorageJSON, req.Metadata)
	if err != nil {
		return errorEnvelope("invalid_auth", err.Error(), http.StatusBadRequest)
	}
	mappings := cred.EffectiveModels(cfg)
	now := time.Now().Unix()
	models := make([]pluginapi.ModelInfo, 0, len(mappings))
	for _, m := range mappings {
		id := m.EffectiveAlias()
		if id == "" {
			continue
		}
		display := m.DisplayName
		if display == "" {
			display = id
		}
		desc := m.Description
		if desc == "" {
			desc = fmt.Sprintf("Gemini pseudo-stream -> %s", m.EffectiveUpstream())
		}
		info := pluginapi.ModelInfo{
			ID:          id,
			Object:      "model",
			Created:     now,
			OwnedBy:     providerID,
			Type:        providerID,
			DisplayName: display,
			Name:        m.EffectiveUpstream(),
			Description: desc,
			UserDefined: true,
		}
		if len(m.ThinkingLevels) > 0 {
			info.Thinking = &pluginapi.ThinkingSupport{
				Levels: append([]string(nil), m.ThinkingLevels...),
			}
		}
		models = append(models, info)
	}
	return okEnvelope(pluginapi.ModelResponse{
		Provider: providerID,
		Models:   models,
	})
}

func loadCredentialFromPayload(storageJSON []byte, metadata map[string]any) (pseudostream.AuthCredential, error) {
	if len(storageJSON) > 0 {
		return pseudostream.ParseAuthCredential(storageJSON)
	}
	if len(metadata) > 0 {
		raw, err := json.Marshal(metadata)
		if err != nil {
			return pseudostream.AuthCredential{}, err
		}
		return pseudostream.ParseAuthCredential(raw)
	}
	return pseudostream.AuthCredential{}, fmt.Errorf("missing auth storage payload")
}

// ---------- ProviderExecutor ----------

func execute(raw []byte, stream bool) []byte {
	started := time.Now()
	var req rpcExecutorRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return errorEnvelope("invalid_request", err.Error(), http.StatusBadRequest)
	}
	cfg := loadConfig()
	cred, err := loadCredentialFromPayload(req.StorageJSON, req.AuthMetadata)
	if err != nil {
		return errorEnvelope("invalid_auth", err.Error(), http.StatusInternalServerError)
	}

	resolved := cred.ResolveModel(cfg, req.Model)
	endpoint, err := cred.EndpointURL(cfg, resolved.UpstreamModel)
	if err != nil {
		return errorEnvelope("invalid_config", err.Error(), http.StatusInternalServerError)
	}

	body, err := pseudostream.PrepareRequestBody(req.Payload, resolved)
	if err != nil {
		return errorEnvelope(pseudostream.ErrorCodeRequestScoped, err.Error(), http.StatusBadRequest)
	}

	headers := cred.MergedHeaders(cfg)
	if cached := wafCookies.Get(endpoint); len(cached) > 0 {
		headers.Set("Cookie", pseudostream.MergeCookieHeader(headers.Get("Cookie"), cached))
	}
	httpResp, err := hostHTTPDo(hostHTTPDoRequest{
		HostCallbackID: req.HostCallbackID,
		Method:         http.MethodPost,
		URL:            endpoint,
		Headers:        headers,
		Body:           body,
	})
	if err == nil {
		if acwVal, isChallenge := pseudostream.SolveACWChallenge(httpResp.Body); isChallenge {
			cookies := pseudostream.ExtractSetCookies(httpResp.Headers)
			cookies["acw_sc__v2"] = acwVal
			wafCookies.Set(endpoint, cookies)
			retryHeaders := headers.Clone()
			retryHeaders.Set("Cookie", pseudostream.MergeCookieHeader(retryHeaders.Get("Cookie"), cookies))
			logf(cfg, "info", "solved acw_sc__v2 challenge, retrying upstream", map[string]any{
				"auth":  cred.Label,
				"model": resolved.UpstreamModel,
			})
			httpResp, err = hostHTTPDo(hostHTTPDoRequest{
				HostCallbackID: req.HostCallbackID,
				Method:         http.MethodPost,
				URL:            endpoint,
				Headers:        retryHeaders,
				Body:           body,
			})
		}
	}
	durMs := time.Since(started).Milliseconds()
	authLabel := cred.Label
	if authLabel == "" {
		authLabel = req.AuthID
	}

	if err != nil {
		history.Add(recent.Record{
			AuthLabel:     authLabel,
			Model:         resolved.RequestedModel,
			UpstreamModel: resolved.UpstreamModel,
			SourceFormat:  req.SourceFormat,
			Stream:        stream,
			Status:        http.StatusBadGateway,
			DurationMs:    durMs,
			Error:         err.Error(),
		})
		logf(cfg, "warn", "upstream transport error", map[string]any{
			"auth":     authLabel,
			"model":    resolved.RequestedModel,
			"upstream": resolved.UpstreamModel,
			"stream":   stream,
			"ms":       durMs,
			"err":      err.Error(),
		})
		return errorEnvelopeDetail(pseudostream.ErrorCodeTransientTransport, err.Error(), http.StatusBadGateway, 0, true)
	}

	if upErr := pseudostream.CheckUpstreamResponse(httpResp.StatusCode, httpResp.Headers, httpResp.Body); upErr != nil {
		history.Add(recent.Record{
			AuthLabel:     authLabel,
			Model:         resolved.RequestedModel,
			UpstreamModel: resolved.UpstreamModel,
			SourceFormat:  req.SourceFormat,
			Stream:        stream,
			Status:        upErr.HTTPStatus,
			DurationMs:    durMs,
			Error:         upErr.Message,
		})
		logf(cfg, "warn", "upstream error", map[string]any{
			"auth":     authLabel,
			"model":    resolved.RequestedModel,
			"upstream": resolved.UpstreamModel,
			"stream":   stream,
			"status":   upErr.HTTPStatus,
			"code":     upErr.Code,
			"ms":       durMs,
		})
		return errorEnvelopeDetail(upErr.Code, upErr.Message, upErr.HTTPStatus, upErr.RetryAfterSeconds, upErr.Retryable)
	}

	history.Add(recent.Record{
		AuthLabel:     authLabel,
		Model:         resolved.RequestedModel,
		UpstreamModel: resolved.UpstreamModel,
		SourceFormat:  req.SourceFormat,
		Stream:        stream,
		Status:        httpResp.StatusCode,
		DurationMs:    durMs,
	})
	logf(cfg, "info", "ok", map[string]any{
		"auth":     authLabel,
		"model":    resolved.RequestedModel,
		"upstream": resolved.UpstreamModel,
		"stream":   stream,
		"status":   httpResp.StatusCode,
		"ms":       durMs,
		"bytes":    len(httpResp.Body),
	})

	respHeaders := cleanHeaders(httpResp.Headers)
	if !stream {
		if respHeaders.Get("Content-Type") == "" {
			respHeaders.Set("Content-Type", "application/json")
		}
		return okEnvelope(pluginapi.ExecutorResponse{
			Payload: httpResp.Body,
			Headers: respHeaders,
		})
	}

	rawChunks, err := pseudostream.BuildPseudoStreamChunks(httpResp.Body)
	if err != nil {
		return errorEnvelope(pseudostream.ErrorCodeUpstreamError, err.Error(), http.StatusBadGateway)
	}
	chunks := make([]pluginapi.ExecutorStreamChunk, 0, len(rawChunks))
	for _, c := range rawChunks {
		chunks = append(chunks, pluginapi.ExecutorStreamChunk{Payload: c})
	}
	respHeaders.Set("Content-Type", "text/event-stream")
	return okEnvelope(rpcExecutorStreamResponse{
		Headers: respHeaders,
		Chunks:  chunks,
	})
}

func hostHTTPDo(req hostHTTPDoRequest) (pluginapi.HTTPResponse, error) {
	raw, err := callHost(pluginabi.MethodHostHTTPDo, req)
	if err != nil {
		return pluginapi.HTTPResponse{}, err
	}
	var resp pluginapi.HTTPResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return resp, fmt.Errorf("decode host http response: %w", err)
	}
	return resp, nil
}

func cleanHeaders(h http.Header) http.Header {
	out := http.Header{}
	for k, v := range h {
		if strings.EqualFold(k, "Content-Length") || strings.EqualFold(k, "Content-Encoding") || strings.EqualFold(k, "Transfer-Encoding") {
			continue
		}
		out[k] = append([]string(nil), v...)
	}
	return out
}
