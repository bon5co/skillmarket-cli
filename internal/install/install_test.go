package install

import (
	"archive/zip"
	"bytes"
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

func TestHostedInstallVerifiesAndExtracts(t *testing.T) {
	archive := testArchive(t, map[string]string{"SKILL.md": "# Browser", "scripts/run.sh": "echo ok"})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archive) }))
	defer server.Close()
	sum := sha256.Sum256(archive)
	destination := filepath.Join(t.TempDir(), "browser")
	err := Skill(context.Background(), &client.Skill{Slug: "browser", SourceType: "upload", DownloadURL: server.URL, Checksum: hex.EncodeToString(sum[:])}, destination, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(destination, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

func TestHostedInstallRejectsTraversal(t *testing.T) {
	archive := testArchive(t, map[string]string{"../escape": "bad", "SKILL.md": "ok"})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archive) }))
	defer server.Close()
	sum := sha256.Sum256(archive)
	err := Skill(context.Background(), &client.Skill{Slug: "bad", SourceType: "upload", DownloadURL: server.URL, Checksum: hex.EncodeToString(sum[:])}, filepath.Join(t.TempDir(), "bad"), server.Client())
	if err == nil {
		t.Fatal("expected traversal to be rejected")
	}
}

func TestHostedInstallRejectsChecksumMismatch(t *testing.T) {
	archive := testArchive(t, map[string]string{"SKILL.md": "ok"})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archive) }))
	defer server.Close()
	err := Skill(context.Background(), &client.Skill{Slug: "bad", SourceType: "upload", DownloadURL: server.URL, Checksum: "wrong"}, filepath.Join(t.TempDir(), "bad"), server.Client())
	if err == nil {
		t.Fatal("expected checksum mismatch")
	}
}

func testArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var body bytes.Buffer
	zw := zip.NewWriter(&body)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return body.Bytes()
}
