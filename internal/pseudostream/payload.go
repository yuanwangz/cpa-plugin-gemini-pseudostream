package pseudostream

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const skipThoughtSignatureValidator = "skip_thought_signature_validator"

// PrepareRequestBody normalizes a CPA Gemini-format request body for upstream
// non-streaming :generateContent delivery.
func PrepareRequestBody(raw []byte, resolved ResolvedModel) ([]byte, error) {
	body := bytes.TrimSpace(raw)
	if len(body) == 0 {
		return nil, fmt.Errorf("empty request payload")
	}
	if !gjson.ValidBytes(body) {
		return nil, fmt.Errorf("invalid json request payload")
	}

	// Unwrap {"request": {...}} envelope if present without top-level contents.
	if reqNode := gjson.GetBytes(body, "request"); reqNode.IsObject() && !gjson.GetBytes(body, "contents").Exists() {
		body = []byte(reqNode.Raw)
	}

	var err error
	// Remove host/routing-only top-level keys rejected by strict Gemini upstreams.
	for _, key := range []string{"model", "session_id"} {
		if gjson.GetBytes(body, key).Exists() {
			if body, err = sjson.DeleteBytes(body, key); err != nil {
				return nil, fmt.Errorf("delete %s: %w", key, err)
			}
		}
	}

	body = sanitizeSystemInstruction(body)
	body = sanitizeThoughtSignatures(body)
	body = ensureBoundaryUserContents(body)
	body = normalizeThinkingConfig(body, resolved)

	return body, nil
}

func normalizeThinkingConfig(body []byte, resolved ResolvedModel) []byte {
	existingLevel := strings.TrimSpace(gjson.GetBytes(body, "generationConfig.thinkingConfig.thinkingLevel").String())
	if existingLevel == "" {
		existingLevel = strings.TrimSpace(gjson.GetBytes(body, "generationConfig.thinkingConfig.thinking_level").String())
		if existingLevel != "" {
			body, _ = sjson.DeleteBytes(body, "generationConfig.thinkingConfig.thinking_level")
		}
	}

	targetLevel := NormalizeThinkingLevel(existingLevel)
	if resolved.ThinkingLevel != "" && (resolved.ForceThinkingLevel || targetLevel == "") {
		targetLevel = resolved.ThinkingLevel
	}

	if targetLevel != "" {
		body, _ = sjson.SetBytes(body, "generationConfig.thinkingConfig.thinkingLevel", targetLevel)
	}

	if resolved.StripThinkingBudget || targetLevel != "" {
		if gjson.GetBytes(body, "generationConfig.thinkingConfig.thinkingBudget").Exists() {
			body, _ = sjson.DeleteBytes(body, "generationConfig.thinkingConfig.thinkingBudget")
		}
		if gjson.GetBytes(body, "generationConfig.thinkingConfig.thinking_budget").Exists() {
			body, _ = sjson.DeleteBytes(body, "generationConfig.thinkingConfig.thinking_budget")
		}
	}

	return body
}

func sanitizeSystemInstruction(body []byte) []byte {
	for _, key := range []string{"systemInstruction", "system_instruction"} {
		parts := gjson.GetBytes(body, key+".parts")
		if !parts.IsArray() {
			continue
		}
		var kept []json.RawMessage
		changed := false
		parts.ForEach(func(_, part gjson.Result) bool {
			if isEmptyJSONObject(part) {
				changed = true
				return true
			}
			kept = append(kept, json.RawMessage(part.Raw))
			return true
		})
		if !changed {
			continue
		}
		if len(kept) == 0 {
			body, _ = sjson.DeleteBytes(body, key)
		} else if encoded, err := json.Marshal(kept); err == nil {
			body, _ = sjson.SetRawBytes(body, key+".parts", encoded)
		}
	}
	return body
}

func isEmptyJSONObject(r gjson.Result) bool {
	if !r.IsObject() {
		return false
	}
	empty := true
	r.ForEach(func(_, _ gjson.Result) bool {
		empty = false
		return false
	})
	return empty
}

// sanitizeThoughtSignatures ensures cross-provider failover from Antigravity/Claude/Codex
// into a standard Gemini upstream does not fail with 400 on incompatible thought signatures.
func sanitizeThoughtSignatures(body []byte) []byte {
	contents := gjson.GetBytes(body, "contents")
	if !contents.IsArray() {
		return body
	}

	var rawContents []map[string]any
	if err := json.Unmarshal([]byte(contents.Raw), &rawContents); err != nil {
		return body
	}

	changed := false
	for ci := range rawContents {
		role, _ := rawContents[ci]["role"].(string)
		partsRaw, ok := rawContents[ci]["parts"].([]any)
		if !ok {
			continue
		}
		isModelTurn := role == "model"
		firstFunctionCallSeen := false

		for pi := range partsRaw {
			part, ok := partsRaw[pi].(map[string]any)
			if !ok {
				continue
			}

			rawSig, hasSig := extractThoughtSig(part)
			if hasKey(part, "functionResponse") || hasKey(part, "function_response") {
				if hasSig {
					delete(part, "thoughtSignature")
					delete(part, "thought_signature")
					changed = true
				}
				continue
			}
			if !isModelTurn {
				continue
			}

			hasFuncCall := hasKey(part, "functionCall") || hasKey(part, "function_call")
			isFirstFuncCall := hasFuncCall && !firstFunctionCallSeen
			isThought, _ := part["thought"].(bool)
			if hasFuncCall || !isThought {
				firstFunctionCallSeen = hasFuncCall
			}
			if !hasFuncCall && !hasSig {
				continue
			}

			cleanSig, valid := cleanGeminiThoughtSignature(rawSig)
			switch {
			case isFirstFuncCall:
				want := skipThoughtSignatureValidator
				if valid && cleanSig != "" {
					want = cleanSig
				}
				if !hasSig || rawSig != want || hasKey(part, "thought_signature") {
					delete(part, "thought_signature")
					part["thoughtSignature"] = want
					changed = true
				}
			case hasSig && valid && cleanSig != "" && cleanSig != skipThoughtSignatureValidator:
				if rawSig != cleanSig || hasKey(part, "thought_signature") {
					delete(part, "thought_signature")
					part["thoughtSignature"] = cleanSig
					changed = true
				}
			case hasSig:
				delete(part, "thoughtSignature")
				delete(part, "thought_signature")
				changed = true
			}
		}
	}

	if !changed {
		return body
	}
	encoded, err := json.Marshal(rawContents)
	if err != nil {
		return body
	}
	updated, err := sjson.SetRawBytes(body, "contents", encoded)
	if err != nil {
		return body
	}
	return updated
}

func extractThoughtSig(part map[string]any) (string, bool) {
	if v, ok := part["thoughtSignature"]; ok {
		s, _ := v.(string)
		return strings.TrimSpace(s), true
	}
	if v, ok := part["thought_signature"]; ok {
		s, _ := v.(string)
		return strings.TrimSpace(s), true
	}
	return "", false
}

func hasKey(m map[string]any, k string) bool {
	v, ok := m[k]
	return ok && v != nil
}

// cleanGeminiThoughtSignature accepts plain Gemini base64 signatures (or gemini:-prefixed ones)
// and rejects foreign provider signatures (e.g. claude:, codex:, antigravity:, empty, invalid base64).
func cleanGeminiThoughtSignature(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if s == skipThoughtSignatureValidator {
		return s, true
	}
	if idx := strings.IndexByte(s, ':'); idx > 0 {
		prefix := strings.ToLower(strings.TrimSpace(s[:idx]))
		rest := strings.TrimSpace(s[idx+1:])
		if prefix != "gemini" {
			return "", false
		}
		s = rest
	}
	if len(s) < 16 {
		return "", false
	}
	if _, err := base64.StdEncoding.DecodeString(s); err != nil {
		if _, err2 := base64.RawStdEncoding.DecodeString(s); err2 != nil {
			return "", false
		}
	}
	return s, true
}

func ensureBoundaryUserContents(body []byte) []byte {
	contents := gjson.GetBytes(body, "contents")
	if !contents.IsArray() {
		return body
	}
	arr := contents.Array()
	if len(arr) == 0 {
		return body
	}
	needLeading := strings.ToLower(strings.TrimSpace(arr[0].Get("role").String())) != "user"
	needTrailing := strings.ToLower(strings.TrimSpace(arr[len(arr)-1].Get("role").String())) != "user"
	if !needLeading && !needTrailing {
		return body
	}

	var items []json.RawMessage
	if err := json.Unmarshal([]byte(contents.Raw), &items); err != nil {
		return body
	}
	userTurn := json.RawMessage(`{"role":"user","parts":[{"text":" "}]}`)
	if needLeading {
		items = append([]json.RawMessage{userTurn}, items...)
	}
	if needTrailing {
		items = append(items, userTurn)
	}
	encoded, err := json.Marshal(items)
	if err != nil {
		return body
	}
	updated, err := sjson.SetRawBytes(body, "contents", encoded)
	if err != nil {
		return body
	}
	return updated
}
