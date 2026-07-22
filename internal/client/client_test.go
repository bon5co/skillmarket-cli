package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDownloadUsesVersionedEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/skills/author/browser/download" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"author":"author","slug":"browser","version":"1","source_type":"git","git_url":"https://github.com/org/repo","git_commit":"0123456789012345678901234567890123456789"}`))
	}))
	defer server.Close()
	c := New(server.URL)
	skill, err := c.Download(context.Background(), "author", "browser")
	if err != nil {
		t.Fatal(err)
	}
	if skill.SourceType != "git" || skill.Slug != "browser" {
		t.Fatalf("skill = %#v", skill)
	}
}
