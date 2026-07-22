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
}

type SearchResult struct {
	Query string `json:"query"`
	Items []struct {
		Name, Description, Author, Slug, Version, CanonicalURL, InstallCommand string
	} `json:"items"`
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

func (c *Client) do(ctx context.Context, method, path string, body *bytes.Reader, out any) error {
	var reqBody io.Reader = http.NoBody
	if body != nil {
		reqBody = body
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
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
