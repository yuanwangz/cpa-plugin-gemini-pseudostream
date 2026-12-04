package pseudostream

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

func TestNormalizeBaseURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://api.example.com", "https://api.example.com"},
		{"https://api.example.com/", "https://api.example.com"},
		{"https://api.example.com/v1beta", "https://api.example.com"},
		{"https://api.example.com/v1beta/", "https://api.example.com"},
		{"https://api.example.com/v1beta/models", "https://api.example.com"},
		{"https://api.example.com/proxy/v1beta", "https://api.example.com/proxy"},
		{"https://api.example.com/v1", "https://api.example.com"},
	}
	for _, tc := range cases {
		got, err := NormalizeBaseURL(tc.in)
		if err != nil {
			t.Fatalf("NormalizeBaseURL(%q) unexpected err: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("NormalizeBaseURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	for _, bad := range []string{"", "not-a-url", "ftp://example.com"} {
		if _, err := NormalizeBaseURL(bad); err == nil {
			t.Errorf("NormalizeBaseURL(%q) expected error", bad)
		}
	}
}

func TestCredentialResolveAndEndpoint(t *testing.T) {
	raw := []byte(`{
		"type": "gemini-pseudostream",
		"label": "demo-upstream",
		"base_url": "https://api.example.com/v1beta",
		"api_key": "sk-test-key",
		"headers": {
			"User-Agent": "custom-agent/1.0"
		},
		"models": [
			{"alias": "gemini-4-hydrogen-xhigh", "name": "gemini-4-neon", "thinking_level": "xhigh", "thinking_levels": ["low", "high", "xhigh"]},
			{"alias": "gemini-4-neon-xhigh", "name": "gemini-4-neon", "thinking_level": "xhigh"}
		]
	}`)
	cred, err := ParseAuthCredential(raw)
	if err != nil {
		t.Fatalf("ParseAuthCredential: %v", err)
	}
	cfg := DefaultConfig()
	cfg.DefaultHeaders = map[string]string{"User-Agent": "global-agent", "X-Custom": "1"}

	res := cred.ResolveModel(cfg, "gemini-4-hydrogen-xhigh")
	if res.UpstreamModel != "gemini-4-neon" || res.ThinkingLevel != "XHIGH" || !res.StripThinkingBudget {
		t.Fatalf("unexpected resolved model: %+v", res)
	}

	ep, err := cred.EndpointURL(cfg, res.UpstreamModel)
	if err != nil {
		t.Fatalf("EndpointURL: %v", err)
	}
	wantEP := "https://api.example.com/v1beta/models/gemini-4-neon:generateContent"
	if ep != wantEP {
		t.Fatalf("EndpointURL = %q, want %q", ep, wantEP)
	}

	hdrs := cred.MergedHeaders(cfg)
	if hdrs.Get("x-goog-api-key") != "sk-test-key" {
		t.Errorf("missing api key header")
	}
	if hdrs.Get("User-Agent") != "custom-agent/1.0" {
		t.Errorf("auth header did not override global header: %q", hdrs.Get("User-Agent"))
	}
	if hdrs.Get("X-Custom") != "1" {
		t.Errorf("missing inherited global header")
	}
}

func TestPrepareRequestBody_ThinkingAndCleanup(t *testing.T) {
	input := []byte(`{
		"model": "gemini-4-hydrogen-xhigh",
		"session_id": "sess-1",
		"systemInstruction": {"parts": [{}, {"text": "sys"}]},
		"contents": [{"role": "user", "parts": [{"text": "hello"}]}],
		"generationConfig": {
			"thinkingConfig": {"thinkingBudget": 1024, "includeThoughts": true}
		}
	}`)
	resolved := ResolvedModel{
		RequestedModel:      "gemini-4-hydrogen-xhigh",
		UpstreamModel:       "gemini-4-neon",
		ThinkingLevel:       "XHIGH",
		StripThinkingBudget: true,
	}
	out, err := PrepareRequestBody(input, resolved)
	if err != nil {
		t.Fatalf("PrepareRequestBody: %v", err)
	}
	if gjson.GetBytes(out, "model").Exists() || gjson.GetBytes(out, "session_id").Exists() {
		t.Fatalf("expected model/session_id stripped: %s", out)
	}
	if got := gjson.GetBytes(out, "generationConfig.thinkingConfig.thinkingLevel").String(); got != "XHIGH" {
		t.Fatalf("thinkingLevel = %q, want XHIGH", got)
	}
	if gjson.GetBytes(out, "generationConfig.thinkingConfig.thinkingBudget").Exists() {
		t.Fatalf("expected thinkingBudget stripped: %s", out)
	}
	if got := len(gjson.GetBytes(out, "systemInstruction.parts").Array()); got != 1 {
		t.Fatalf("expected empty systemInstruction part removed, got %d", got)
	}
}

func TestPrepareRequestBody_SanitizeThoughtSignatures(t *testing.T) {
	validB64 := base64.StdEncoding.EncodeToString([]byte("valid-gemini-thought-signature-bytes"))
	input := []byte(`{
		"contents": [
			{"role": "model", "parts": [
				{"functionCall": {"name": "search", "args": {}}, "thoughtSignature": "claude:foreign-sig"},
				{"text": "hi", "thoughtSignature": "gemini:` + validB64 + `"}
			]},
			{"role": "user", "parts": [
				{"functionResponse": {"name": "search", "response": {}}, "thoughtSignature": "should-drop"}
			]}
		]
	}`)
	out, err := PrepareRequestBody(input, ResolvedModel{UpstreamModel: "gemini-4-neon"})
	if err != nil {
		t.Fatalf("PrepareRequestBody: %v", err)
	}
	// Leading user turn should be prepended because contents started with model.
	if gjson.GetBytes(out, "contents.0.role").String() != "user" {
		t.Fatalf("expected leading user turn: %s", out)
	}
	if got := gjson.GetBytes(out, "contents.1.parts.0.thoughtSignature").String(); got != skipThoughtSignatureValidator {
		t.Fatalf("first functionCall signature = %q, want %q", got, skipThoughtSignatureValidator)
	}
	if got := gjson.GetBytes(out, "contents.1.parts.1.thoughtSignature").String(); got != validB64 {
		t.Fatalf("gemini-prefixed signature not stripped cleanly: %q", got)
	}
	if gjson.GetBytes(out, "contents.2.parts.0.thoughtSignature").Exists() {
		t.Fatalf("expected functionResponse thoughtSignature dropped")
	}
}

func TestCheckUpstreamResponseAndChunks(t *testing.T) {
	// 429 with Retry-After
	hdr := http.Header{"Retry-After": {"45"}}
	uErr := CheckUpstreamResponse(http.StatusTooManyRequests, hdr, []byte(`{"error":{"message":"quota exceeded"}}`))
	if uErr == nil || uErr.HTTPStatus != 429 || uErr.RetryAfterSeconds != 45 || !uErr.Retryable {
		t.Fatalf("unexpected 429 error classification: %+v", uErr)
	}

	// 400 -> request_scoped
	uErr400 := CheckUpstreamResponse(http.StatusBadRequest, nil, []byte(`{"error":{"message":"bad arg"}}`))
	if uErr400 == nil || uErr400.Code != ErrorCodeRequestScoped {
		t.Fatalf("expected request_scoped for 400, got: %+v", uErr400)
	}

	// 200 with promptFeedback blockReason and no candidates
	uErrBlock := CheckUpstreamResponse(http.StatusOK, nil, []byte(`{"promptFeedback":{"blockReason":"PROHIBITED_CONTENT"}}`))
	if uErrBlock == nil || !strings.Contains(uErrBlock.Message, "PROHIBITED_CONTENT") {
		t.Fatalf("expected blockReason error, got: %+v", uErrBlock)
	}

	// Valid 200 multi-line JSON -> compact + [DONE]
	validResp := []byte("{\n  \"candidates\": [{\"content\": {\"role\": \"model\", \"parts\": [{\"text\": \"ok\"}]}, \"finishReason\": \"STOP\"}],\n  \"usageMetadata\": {\"promptTokenCount\": 5, \"candidatesTokenCount\": 2, \"totalTokenCount\": 7}\n}")
	if err := CheckUpstreamResponse(http.StatusOK, nil, validResp); err != nil {
		t.Fatalf("unexpected error on valid response: %+v", err)
	}
	chunks, err := BuildPseudoStreamChunks(validResp)
	if err != nil {
		t.Fatalf("BuildPseudoStreamChunks: %v", err)
	}
	if len(chunks) != 2 {
		t.Fatalf("len(chunks) = %d, want 2", len(chunks))
	}
	if strings.Contains(string(chunks[0]), "\n") {
		t.Fatalf("expected compact single-line JSON chunk, got: %q", chunks[0])
	}
	if string(chunks[1]) != "[DONE]" {
		t.Fatalf("second chunk = %q, want [DONE]", chunks[1])
	}
}

func TestCheckUpstreamResponseHTMLBlocked(t *testing.T) {
	errHTML := CheckUpstreamResponse(200, nil, []byte(`<html><script>alert(1)</script></html>`))
	if errHTML == nil || errHTML.HTTPStatus != http.StatusBadGateway || !errHTML.Retryable {
		t.Fatalf("expected non-JSON 200 HTML to return retryable 502, got %+v", errHTML)
	}
	if ok := CheckUpstreamResponse(200, nil, []byte(`{"candidates":[]}`)); ok != nil {
		t.Fatalf("expected valid JSON 200 to pass, got %+v", ok)
	}
}

func TestSolveACWChallengeAndCookies(t *testing.T) {
	sample := []byte(`<html><script>var arg1='EC430048BF3C03566F9BC732C6811D488AB5D9DA';document.cookie="acw_sc__v2="+x;</script></html>`)
	val, ok := SolveACWChallenge(sample)
	if !ok {
		t.Fatalf("expected acw_sc__v2 challenge to be detected")
	}
	const want = "6b129189fb11c875c616deeb0c85a44347c1aeb0"
	if val != want {
		t.Fatalf("acw_sc__v2 mismatch: got %q want %q", val, want)
	}
	if _, ok := SolveACWChallenge([]byte(`{"candidates":[]}`)); ok {
		t.Fatalf("JSON response must not trigger challenge detection")
	}
	hdr := http.Header{}
	hdr.Add("Set-Cookie", "acw_tc=abc123; path=/; HttpOnly")
	hdr.Add("Set-Cookie", "cdn_sec_tc=xyz789; path=/")
	got := ExtractSetCookies(hdr)
	if got["acw_tc"] != "abc123" || got["cdn_sec_tc"] != "xyz789" {
		t.Fatalf("unexpected extracted cookies: %+v", got)
	}
	got["acw_sc__v2"] = val
	merged := MergeCookieHeader("foo=bar", got)
	if !strings.Contains(merged, "foo=bar") || !strings.Contains(merged, "acw_sc__v2="+want) || !strings.Contains(merged, "acw_tc=abc123") {
		t.Fatalf("unexpected merged cookie header: %q", merged)
	}
}
