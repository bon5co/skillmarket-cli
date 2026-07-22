package install

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/bon5co/skillmarket-cli/internal/client"
)

func TestHostedInstallsVerifiedFiles(t *testing.T) {
	body := []byte("# Browser")
	sum := sha256.Sum256(body)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	defer server.Close()
	destination := filepath.Join(t.TempDir(), "browser")
	skill := &client.Skill{SourceType: "upload", Files: []client.File{{Path: "SKILL.md", URL: server.URL, Checksum: hex.EncodeToString(sum[:])}}}
	if err := Skill(context.Background(), skill, destination, server.Client()); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(destination, "SKILL.md"))
	if err != nil || string(got) != string(body) {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestHostedRejectsUnsafePath(t *testing.T) {
	skill := &client.Skill{SourceType: "upload", Files: []client.File{{Path: "../escape", URL: "unused"}}}
	if err := Skill(context.Background(), skill, filepath.Join(t.TempDir(), "bad"), http.DefaultClient); err == nil {
		t.Fatal("expected unsafe path rejection")
	}
}

func TestHostedRejectsChecksumMismatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("wrong")) }))
	defer server.Close()
	skill := &client.Skill{SourceType: "upload", Files: []client.File{{Path: "SKILL.md", URL: server.URL, Checksum: "deadbeef"}}}
	if err := Skill(context.Background(), skill, filepath.Join(t.TempDir(), "bad"), server.Client()); err == nil {
		t.Fatal("expected checksum rejection")
	}
}
