package pseudostream

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMaskAPIKey(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"short", "***"},
		{"12345678", "***"},
		{"1234567890", "123***7890"},
		{"sk-1234567890abcdef", "sk-123***cdef"},
	}
	for _, tc := range cases {
		if got := MaskAPIKey(tc.in); got != tc.want {
			t.Errorf("MaskAPIKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSanitizeCredentialFileName(t *testing.T) {
	got, err := SanitizeCredentialFileName("upstream-2", "")
	if err != nil || got != "upstream-2.json" {
		t.Fatalf("got (%q, %v), want (upstream-2.json, nil)", got, err)
	}
	got, err = SanitizeCredentialFileName("", "My Backup Key #2")
	if err != nil || got != "gemini-pseudostream-my-backup-key-2.json" {
		t.Fatalf("got (%q, %v), want (gemini-pseudostream-my-backup-key-2.json, nil)", got, err)
	}
	for _, bad := range []string{"../evil.json", "a/b.json", `a\b.json`, "bad name!.json", ".json"} {
		if _, err := SanitizeCredentialFileName(bad, ""); err == nil {
			t.Errorf("SanitizeCredentialFileName(%q) expected error", bad)
		}
	}
}

func TestBuildCredentialJSON_CreateAndUpdate(t *testing.T) {
	prio := -1
	created, err := BuildCredentialJSON(CredentialSaveInput{
		Label:      "upstream-a",
		Priority:   &prio,
		BaseURL:    "https://api.example.com/v1beta/",
		APIKey:     "sk-initial-secret-1234",
		APIVersion: "v1beta",
		Headers:    map[string]string{"User-Agent": "custom-client/1.0", "Empty": "  "},
		Models: []ModelMapping{
			{Alias: "gemini-pro-high", Name: "gemini-pro", ThinkingLevel: "high", ThinkingLevels: []string{"LOW", "HIGH"}},
		},
	}, nil)
	if err != nil {
		t.Fatalf("BuildCredentialJSON create: %v", err)
	}

	sum, err := SummarizeCredential("gemini-pseudostream-a.json", "idx-1", created)
	if err != nil {
		t.Fatalf("SummarizeCredential: %v", err)
	}
	if sum.BaseURL != "https://api.example.com" {
		t.Errorf("BaseURL = %q", sum.BaseURL)
	}
	if sum.Priority == nil || *sum.Priority != -1 {
		t.Errorf("Priority = %v, want -1", sum.Priority)
	}
	if sum.APIKeyMasked != "sk-ini***1234" || !sum.HasAPIKey {
		t.Errorf("APIKeyMasked = %q, HasAPIKey = %v", sum.APIKeyMasked, sum.HasAPIKey)
	}
	if len(sum.Headers) != 1 || sum.Headers["User-Agent"] != "custom-client/1.0" {
		t.Errorf("Headers = %+v", sum.Headers)
	}
	if len(sum.Models) != 1 || sum.Models[0].ThinkingLevel != "HIGH" {
		t.Errorf("Models = %+v", sum.Models)
	}

	// Simulate an existing file containing an extra unknown field like "weight" and "note".
	var withExtra map[string]any
	if err := json.Unmarshal(created, &withExtra); err != nil {
		t.Fatalf("unmarshal created: %v", err)
	}
	withExtra["weight"] = 5
	existingRaw, _ := json.Marshal(withExtra)

	// Update without providing api_key: must preserve existing api_key and unknown fields.
	zero := 0
	updated, err := BuildCredentialJSON(CredentialSaveInput{
		Label:      "upstream-a-v2",
		Priority:   &zero,
		BaseURL:    "https://api.example.com",
		APIKey:     "",
		APIVersion: "v1beta",
		Disabled:   true,
		Models: []ModelMapping{
			{Alias: "gemini-pro-high", Name: "gemini-pro", ThinkingLevel: "HIGH"},
		},
	}, existingRaw)
	if err != nil {
		t.Fatalf("BuildCredentialJSON update: %v", err)
	}
	var merged map[string]any
	if err := json.Unmarshal(updated, &merged); err != nil {
		t.Fatalf("unmarshal updated: %v", err)
	}
	if merged["api_key"] != "sk-initial-secret-1234" {
		t.Errorf("api_key was not preserved: %v", merged["api_key"])
	}
	if merged["weight"] != float64(5) {
		t.Errorf("unknown field weight was lost: %v", merged["weight"])
	}
	if merged["priority"] != float64(0) {
		t.Errorf("priority = %v, want 0", merged["priority"])
	}
	if merged["disabled"] != true {
		t.Errorf("disabled = %v, want true", merged["disabled"])
	}
}

func TestBuildCredentialJSON_RejectsForeignProvider(t *testing.T) {
	foreign := []byte(`{"type":"antigravity","email":"a@example.com"}`)
	_, err := BuildCredentialJSON(CredentialSaveInput{
		BaseURL: "https://api.example.com",
		APIKey:  "sk-test-1234567890",
	}, foreign)
	if err == nil || !strings.Contains(err.Error(), "antigravity") {
		t.Fatalf("expected foreign provider rejection, got %v", err)
	}
}
