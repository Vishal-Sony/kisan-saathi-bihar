package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeGemini imitates the generateContent endpoint so the client is tested without network or quota.
func fakeGemini(t *testing.T, status int, body string) *Gemini {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "models/test-model:generateContent") {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	g, err := newGemini(context.Background(), "test-key", "test-model", srv.URL+"/")
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestGeminiGenerateJSON(t *testing.T) {
	ok := `{"candidates":[{"content":{"role":"model","parts":[{"text":"{\"headline\":\"Sell to PACS\"}"}]}}]}`
	tests := []struct {
		name    string
		status  int
		body    string
		want    string
		wantErr bool
	}{
		{"answer", 200, ok, `{"headline":"Sell to PACS"}`, false},
		{"empty_answer", 200, `{"candidates":[]}`, "", true},
		{"server_error", 500, `{"error":{"code":500,"message":"boom"}}`, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := fakeGemini(t, tt.status, tt.body).GenerateJSON(context.Background(), "system", "prompt", map[string]any{"type": "object"})
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Fatalf("got %q err %v", got, err)
			}
		})
	}
}
