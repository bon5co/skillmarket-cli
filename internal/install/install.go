package install

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/bon5co/skillmarket-cli/internal/client"
)

const maxArchive = 10 << 20

func Skill(ctx context.Context, skill *client.Skill, destination string, httpClient *http.Client) error {
	if _, err := os.Stat(destination); err == nil {
		return fmt.Errorf("destination already exists: %s", destination)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	parent := filepath.Dir(destination)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".skillmarket-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	switch skill.SourceType {
	case "upload":
		err = hosted(ctx, skill, stage, httpClient)
	case "git":
		err = git(ctx, skill, stage)
	default:
		err = fmt.Errorf("unsupported skill source %q", skill.SourceType)
	}
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(stage, "SKILL.md")); err != nil {
		return errors.New("installed skill does not contain root SKILL.md")
	}
	return os.Rename(stage, destination)
}

func hosted(ctx context.Context, skill *client.Skill, stage string, httpClient *http.Client) error {
	if skill.DownloadURL == "" {
		return errors.New("registry did not return a download URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, skill.DownloadURL, nil)
	if err != nil {
		return err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("download archive: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("download archive: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxArchive+1))
	if err != nil {
		return err
	}
	if len(data) > maxArchive {
		return errors.New("archive exceeds 10 MiB limit")
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), skill.Checksum) {
		return errors.New("archive checksum does not match registry metadata")
	}
	return extract(data, stage)
}

func extract(data []byte, destination string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("open archive: %w", err)
	}
	for _, file := range zr.File {
		clean := filepath.Clean(filepath.FromSlash(file.Name))
		if clean == "." || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("unsafe archive path %q", file.Name)
		}
		if file.Mode()&os.ModeSymlink != 0 || (!file.FileInfo().IsDir() && !file.Mode().IsRegular()) {
			return fmt.Errorf("unsafe archive entry %q", file.Name)
		}
		target := filepath.Join(destination, clean)
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		r, err := file.Open()
		if err != nil {
			return err
		}
		w, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			r.Close()
			return err
		}
		written, copyErr := io.Copy(w, io.LimitReader(r, (5<<20)+1))
		closeErr := w.Close()
		r.Close()
		if copyErr != nil {
			return copyErr
		}
		if written > 5<<20 {
			return fmt.Errorf("archive entry %q exceeds 5 MiB", file.Name)
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func git(ctx context.Context, skill *client.Skill, stage string) error {
	if skill.GitURL == "" || skill.GitCommit == "" {
		return errors.New("registry returned incomplete Git provenance")
	}
	repo := stage + "-repo"
	defer os.RemoveAll(repo)
	if err := run(ctx, "git", "clone", "--quiet", "--filter=blob:none", "--no-checkout", skill.GitURL, repo); err != nil {
		return err
	}
	if err := run(ctx, "git", "-C", repo, "checkout", "--quiet", "--detach", skill.GitCommit); err != nil {
		return err
	}
	source := repo
	if skill.GitPath != "" {
		clean := filepath.Clean(filepath.FromSlash(skill.GitPath))
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return errors.New("registry returned unsafe Git path")
		}
		source = filepath.Join(repo, clean)
	}
	return copyTree(source, stage)
}

func copyTree(source, destination string) error {
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("Git skill contains symlink %q", rel)
		}
		target := filepath.Join(destination, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("Git skill contains special file %q", rel)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		written, err := io.Copy(out, io.LimitReader(in, (5<<20)+1))
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if written > 5<<20 {
			return fmt.Errorf("Git skill file %q exceeds 5 MiB", rel)
		}
		return closeErr
	})
}

func run(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s failed: %w: %s", name, err, strings.TrimSpace(string(output)))
	}
	return nil
}
