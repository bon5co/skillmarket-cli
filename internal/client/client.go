package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

type Skill struct {
	ID             string `json:"id"`
	Author         string `json:"author"`
	Slug           string `json:"slug"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Version        string `json:"version"`
	SourceType     string `json:"source_type"`
	Checksum       string `json:"checksum"`
	SizeBytes      int64  `json:"size_bytes"`
	Downloads      int64  `json:"downloads"`
	Stars          int64  `json:"stars"`
	DownloadURL    string `json:"download_url"`
	GitURL         string `json:"git_url"`
	GitCommit      string `json:"git_commit"`
	GitPath        string `json:"git_path"`
	InstallCommand string `json:"install_command"`
	Files          []File `json:"files"`
}
type File struct {
	Path        string `json:"path"`
	Checksum    string `json:"checksum"`
	ContentType string `json:"content_type"`
	URL         string `json:"url"`
	SizeBytes   int64  `json:"size_bytes"`
}

type SearchResult struct {
	Query string `json:"query"`
	Items []struct {
		Name, Description, Author, Slug, Version, CanonicalURL, InstallCommand string
	} `json:"items"`
}
type Skillset struct {
	ID            string           `json:"id"`
	Author        string           `json:"author"`
	Slug          string           `json:"slug"`
	Name          string           `json:"name"`
	Description   string           `json:"description"`
	GitURL        string           `json:"git_url"`
	DefaultBranch string           `json:"default_branch"`
	CurrentCommit string           `json:"current_commit"`
	SourceStars   int64            `json:"source_stars"`
	Skills        []SkillsetMember `json:"skills"`
}
type SkillsetMember struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Author      string `json:"author"`
	Slug        string `json:"slug"`
	Version     string `json:"version"`
	GitPath     string `json:"git_path"`
}
type PublishedSkill struct {
	ID           string `json:"id"`
	CanonicalURL string `json:"canonical_url"`
	SourceType   string `json:"source_type"`
}
type PublishRequest struct {
	Slug        string        `json:"slug"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Readme      string        `json:"readme"`
	Version     string        `json:"version"`
	Changelog   string        `json:"changelog"`
	Files       []PublishFile `json:"files"`
	Tags        []string      `json:"tags"`
}
type PublishFile struct {
	Path          string `json:"path"`
	ContentBase64 string `json:"content_base64"`
}

func New(baseURL string) *Client {
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), HTTP: &http.Client{Timeout: 30 * time.Second}}
}

func (c *Client) Search(ctx context.Context, query string) (*SearchResult, error) {
	var out SearchResult
	err := c.do(ctx, http.MethodGet, "/api/v1/skills?q="+url.QueryEscape(query), nil, &out)
	return &out, err
}

func (c *Client) Download(ctx context.Context, author, slug string) (*Skill, error) {
	var out Skill
	path := "/api/v1/skills/" + url.PathEscape(author) + "/" + url.PathEscape(slug) + "/download"
	err := c.do(ctx, http.MethodPost, path, bytes.NewReader(nil), &out)
	return &out, err
}
func (c *Client) Skillset(ctx context.Context, author, slug string) (*Skillset, error) {
	var out Skillset
	err := c.do(ctx, http.MethodGet, "/api/v1/skillsets/"+url.PathEscape(author)+"/"+url.PathEscape(slug), nil, &out)
	return &out, err
}

func (c *Client) LocalToken(ctx context.Context, username, password string) (string, error) {
	payload, _ := json.Marshal(map[string]string{"username": username, "password": password, "name": "SkillMarket CLI local test"})
	var out struct {
		Token string `json:"token"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/v1/auth/local-token", bytes.NewReader(payload), &out); err != nil {
		return "", err
	}
	return out.Token, nil
}
func (c *Client) Publish(ctx context.Context, token string, input PublishRequest) (*PublishedSkill, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	var out PublishedSkill
	err = c.doAuth(ctx, http.MethodPost, "/api/v1/skills", bytes.NewReader(payload), token, &out)
	return &out, err
}

func (c *Client) do(ctx context.Context, method, path string, body *bytes.Reader, out any) error {
	return c.doAuth(ctx, method, path, body, "", out)
}
func (c *Client) doAuth(ctx context.Context, method, path string, body *bytes.Reader, token string, out any) error {
	var reqBody io.Reader = http.NoBody
	if body != nil {
		reqBody = body
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("contact SkillMarket: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		var problem struct {
			Detail string `json:"detail"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&problem)
		if problem.Detail == "" {
			problem.Detail = resp.Status
		}
		return fmt.Errorf("SkillMarket: %s", problem.Detail)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode SkillMarket response: %w", err)
	}
	return nil
}
