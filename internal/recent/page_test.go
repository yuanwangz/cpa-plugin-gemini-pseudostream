package recent

import (
	"strings"
	"testing"
)

func TestPanelPageFormatting(t *testing.T) {
	body := string(PanelPage("/v0/management/gemini-pseudostream/credentials", "/v0/management/gemini-pseudostream/recent", "credentials"))
	if strings.Contains(body, "%!(") {
		t.Fatalf("PanelPage contains unescaped fmt verb artifact")
	}
	if !strings.Contains(body, `"/v0/management/gemini-pseudostream/credentials"`) {
		t.Fatalf("PanelPage missing credentials API path")
	}
	if !strings.Contains(body, `"initialTab":"credentials"`) {
		t.Fatalf("PanelPage missing initialTab config")
	}
	recentBody := string(PanelPage("/v0/management/gemini-pseudostream/credentials", "/v0/management/gemini-pseudostream/recent", "recent"))
	if !strings.Contains(recentBody, `"initialTab":"recent"`) {
		t.Fatalf("PanelPage did not preserve recent initialTab")
	}
}
