# cpa-plugin-gemini-pseudostream

A standalone CLIProxyAPI (`v8`) provider plugin (`AuthProvider` + `ModelProvider` + `ProviderExecutor`) for Gemini upstreams that only support non-streaming `:generateContent`.

## Features

- **Native CPA priority & failover integration**: Credentials are managed as standard JSON auth files in CPA's `auth-dir` (`"type": "gemini-pseudostream"`), inheriting CPA's native `priority`, `disabled`, `weight`, `proxy_url`, cooldown, and failover pool scheduling alongside native providers.
- **Pseudo-streaming**: Accepts streaming requests from any CPA client format (OpenAI Chat Completions, OpenAI Responses, Claude Messages, or Gemini), sends a non-streaming `:generateContent` request upstream through CPA's `host.http.do`, and emits standard Gemini stream chunks + `[DONE]` so CPA's translators and pre-first-token SSE keepalive work seamlessly.
- **Model aliases & thinkingLevel mapping**: Map host-facing model IDs (e.g. `gemini-4-hydrogen-xhigh`) to upstream model names (`gemini-4-neon`) with automatic `thinkingLevel` normalization and `thinkingBudget` stripping.
- **Custom request headers**: Configure global or per-credential headers (such as custom `User-Agent`).
- **Built-in credential manager UI**: Manage multiple `gemini-pseudostream` credentials directly from CPA / `oh-my-cpa` (via the plugin menu or Connect Account -> Open Plugin Page): add, edit, clone from template, toggle enable/disable, or delete credentials with hot reload. API keys are always redacted in list responses and preserved automatically when left blank during edits.
- **Cross-provider failover safety**: Automatically normalizes base URLs (preventing duplicated `/v1beta/v1beta`), strips host-only fields, cleans empty `systemInstruction` parts, and sanitizes cross-provider `thoughtSignature` fields.

## Auth File Example

Place a JSON file in CPA's `auth-dir` (e.g. `gemini-pseudostream-upstream.json`):

```json
{
  "type": "gemini-pseudostream",
  "label": "upstream-gemini-pseudo",
  "priority": -1,
  "base_url": "https://api.example.com",
  "api_key": "YOUR_API_KEY",
  "api_version": "v1beta",
  "headers": {
    "User-Agent": "your-client-user-agent"
  },
  "models": [
    {
      "alias": "gemini-4-neon-xhigh",
      "name": "gemini-4-neon",
      "thinking_level": "XHIGH",
      "thinking_levels": ["low", "medium", "high", "xhigh"]
    }
  ]
}
```

## Build

```bash
make test
make build
```
