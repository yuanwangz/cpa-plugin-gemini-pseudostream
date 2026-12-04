package pseudostream

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

// Recognized CPA pluginabi error codes (kept as literals for ABI compatibility across v8.0.x - v8.1.x).
const (
	ErrorCodeRequestScoped      = "request_scoped"
	ErrorCodeModelNotFound      = "model_not_found"
	ErrorCodeNotImplemented     = "not_implemented"
	ErrorCodeTransientTransport = "transient_transport"
	ErrorCodeUpstreamError      = "upstream_error"
)

// UpstreamError represents a classified error suitable for CPA cooldown and failover decisions.
type UpstreamError struct {
	Code              string
	Message           string
	HTTPStatus        int
	RetryAfterSeconds int
	Retryable         bool
}

// CheckUpstreamResponse validates an upstream HTTP response and classifies errors for CPA.
func CheckUpstreamResponse(status int, headers http.Header, body []byte) *UpstreamError {
	if status < 200 || status >= 300 {
		msg := summarizeErrorBody(body, status)
		retryAfter := parseRetryAfterSeconds(headers)
		code := ErrorCodeUpstreamError
		retryable := status == http.StatusTooManyRequests || status >= 500
		switch status {
		case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
			code = ErrorCodeRequestScoped
		case http.StatusNotFound:
			code = ErrorCodeModelNotFound
		}
		return &UpstreamError{
			Code:              code,
			Message:           msg,
			HTTPStatus:        status,
			RetryAfterSeconds: retryAfter,
			Retryable:         retryable,
		}
	}

	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return &UpstreamError{
			Code:       ErrorCodeUpstreamError,
			Message:    "upstream returned empty response body",
			HTTPStatus: http.StatusBadGateway,
			Retryable:  true,
		}
	}
	if !gjson.ValidBytes(trimmed) {
		return &UpstreamError{
			Code:       ErrorCodeUpstreamError,
			Message:    fmt.Sprintf("upstream returned non-JSON body: %s", clipString(string(trimmed), 300)),
			HTTPStatus: http.StatusBadGateway,
			Retryable:  true,
		}
	}

	candidates := gjson.GetBytes(trimmed, "candidates")
	if !candidates.IsArray() || len(candidates.Array()) == 0 {
		if reason := strings.TrimSpace(gjson.GetBytes(trimmed, "promptFeedback.blockReason").String()); reason != "" {
			return &UpstreamError{
				Code:       ErrorCodeRequestScoped,
				Message:    fmt.Sprintf("prompt blocked by upstream (%s)", reason),
				HTTPStatus: http.StatusBadGateway,
				Retryable:  false,
			}
		}
	}

	return nil
}

// BuildPseudoStreamChunks converts a complete non-streaming Gemini JSON response into
// the sequence of chunks expected by CPA's Gemini stream translators:
// 1) Compact single-line Gemini JSON payload (parsed by usage observer and all client translators).
// 2) Terminal "[DONE]" sentinel (triggers Claude message_stop / OpenAI flush, dropped by Gemini passthrough).
func BuildPseudoStreamChunks(body []byte) ([][]byte, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("empty upstream response")
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, trimmed); err != nil {
		return nil, fmt.Errorf("compact gemini response json: %w", err)
	}
	return [][]byte{
		compact.Bytes(),
		[]byte("[DONE]"),
	}, nil
}

func summarizeErrorBody(body []byte, status int) string {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return fmt.Sprintf("upstream HTTP %d", status)
	}
	if gjson.ValidBytes(trimmed) {
		if msg := strings.TrimSpace(gjson.GetBytes(trimmed, "error.message").String()); msg != "" {
			return clipString(msg, 1024)
		}
		if msg := strings.TrimSpace(gjson.GetBytes(trimmed, "message").String()); msg != "" {
			return clipString(msg, 1024)
		}
	}
	return clipString(string(trimmed), 1024)
}

func parseRetryAfterSeconds(headers http.Header) int {
	if headers == nil {
		return 0
	}
	raw := strings.TrimSpace(headers.Get("Retry-After"))
	if raw == "" {
		return 0
	}
	if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
		return secs
	}
	if t, err := http.ParseTime(raw); err == nil {
		if d := int(time.Until(t).Seconds()); d > 0 {
			return d
		}
	}
	return 0
}

func clipString(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
