package install

import (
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

const maxFile = 10 << 20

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

func Skillset(ctx context.Context, set *client.Skillset, parent string) error {
	for _, m := range set.Skills {
		destination := filepath.Join(parent, m.Slug)
		if _, err := os.Stat(destination); err == nil {
			return fmt.Errorf("destination already exists: %s", destination)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	checkout, err := os.MkdirTemp(parent, ".skillmarket-set-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(checkout)
	if err := run(ctx, "git", "clone", "--quiet", "--filter=blob:none", "--no-checkout", set.GitURL, checkout); err != nil {
		return err
	}
	if err := run(ctx, "git", "-C", checkout, "checkout", "--quiet", "--detach", set.CurrentCommit); err != nil {
		return err
	}
	for _, m := range set.Skills {
		clean := filepath.Clean(filepath.FromSlash(m.GitPath))
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("unsafe skill path %q", m.GitPath)
		}
		source := filepath.Join(checkout, clean)
		stage, err := os.MkdirTemp(parent, ".skillmarket-")
		if err != nil {
			return err
		}
		if err := copyTree(source, stage); err != nil {
			os.RemoveAll(stage)
			return err
		}
		if _, err := os.Stat(filepath.Join(stage, "SKILL.md")); err != nil {
			os.RemoveAll(stage)
			return fmt.Errorf("%s does not contain root SKILL.md", m.Slug)
		}
		if err := os.Rename(stage, filepath.Join(parent, m.Slug)); err != nil {
			os.RemoveAll(stage)
			return err
		}
	}
	return nil
}

func hosted(ctx context.Context, skill *client.Skill, stage string, httpClient *http.Client) error {
	if len(skill.Files) == 0 {
		return errors.New("registry did not return skill files")
	}
	for _, file := range skill.Files {
		target, err := safeTarget(stage, file.Path)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, file.URL, nil)
		if err != nil {
			return err
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("download %s: %w", file.Path, err)
		}
		if resp.StatusCode/100 != 2 {
			resp.Body.Close()
			return fmt.Errorf("download %s: %s", file.Path, resp.Status)
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxFile+1))
		resp.Body.Close()
		if readErr != nil {
			return readErr
		}
		if len(data) > maxFile {
			return fmt.Errorf("file %q exceeds size limit", file.Path)
		}
		sum := sha256.Sum256(data)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), file.Checksum) {
			return fmt.Errorf("file %q checksum does not match registry metadata", file.Path)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func safeTarget(root, name string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe file path %q", name)
	}
	return filepath.Join(root, clean), nil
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
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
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
		if info.Size() > maxFile {
			return fmt.Errorf("Git skill file %q exceeds size limit", rel)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}
func run(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s failed: %w: %s", name, err, strings.TrimSpace(string(output)))
	}
	return nil
}
