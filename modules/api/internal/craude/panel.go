// Package craude implements the server-aware assistant behind `/nds ai`.
//
// The model never receives a generic "you are a Minecraft helper" prompt. It
// receives read-only tools backed by a snapshot of the real server: plugin
// configs and datapack ZIP contents downloaded from the EnxadaHost panel API.
// There is no write token in the model context, and this package has no method
// that writes to the panel or runs a console command by construction.
package craude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrTooLarge is returned when a panel file exceeds the configured cap.
var ErrTooLarge = errors.New("arquivo do painel maior que o limite")

const panelUserAgent = "Mozilla/5.0 (compatible; nds-craude-readonly/1.0)"

// PanelEntry is one entry returned by the panel files/list endpoint.
type PanelEntry struct {
	Name   string `json:"name"`
	IsFile bool   `json:"is_file"`
	Size   int64  `json:"size"`
}

// PanelReader is deliberately the smallest possible read-only surface of the
// EnxadaHost panel. There is no Write, no Command and no generic request method.
type PanelReader interface {
	List(ctx context.Context, dir string) ([]PanelEntry, error)
	Download(ctx context.Context, path string, maxBytes int64) ([]byte, error)
}

// PanelClient speaks only to the two read endpoints of the panel API:
// GET files/list and GET files/download (following the signed URL).
type PanelClient struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewPanelClient expects baseURL to include `/api/client/servers/<id>`.
func NewPanelClient(baseURL, token string) *PanelClient {
	return &PanelClient{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		token:   strings.TrimSpace(token),
		http: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

type panelListResponse struct {
	Data []struct {
		Attributes PanelEntry `json:"attributes"`
	} `json:"data"`
}

type panelDownloadResponse struct {
	Attributes struct {
		URL string `json:"url"`
	} `json:"attributes"`
}

// List reads one directory of the server through the panel API.
func (c *PanelClient) List(ctx context.Context, dir string) ([]PanelEntry, error) {
	endpoint := c.baseURL + "/files/list?directory=" + url.QueryEscape(dir)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("panel list request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("User-Agent", panelUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("panel list: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("panel list status %d", resp.StatusCode)
	}
	var payload panelListResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("panel list decode: %w", err)
	}
	entries := make([]PanelEntry, 0, len(payload.Data))
	for _, item := range payload.Data {
		entries = append(entries, item.Attributes)
	}
	return entries, nil
}

// Download fetches one file through the panel's signed URL, refusing anything
// larger than maxBytes. The signed URL is never logged.
func (c *PanelClient) Download(ctx context.Context, path string, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		return nil, ErrTooLarge
	}
	metaEndpoint := c.baseURL + "/files/download?file=" + url.QueryEscape(path)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metaEndpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("panel download request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("User-Agent", panelUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("panel download meta: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("panel download status %d", resp.StatusCode)
	}
	var payload panelDownloadResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("panel download meta decode: %w", err)
	}
	signed := strings.TrimSpace(payload.Attributes.URL)
	if signed == "" {
		return nil, errors.New("panel download sem URL")
	}
	parsed, err := url.Parse(signed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("panel download URL inválida")
	}

	fileReq, err := http.NewRequestWithContext(ctx, http.MethodGet, signed, nil)
	if err != nil {
		return nil, fmt.Errorf("panel download file request: %w", err)
	}
	fileReq.Header.Set("User-Agent", panelUserAgent)
	fileResp, err := c.http.Do(fileReq)
	if err != nil {
		return nil, fmt.Errorf("panel download file: %w", err)
	}
	defer fileResp.Body.Close()
	if fileResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("panel download file status %d", fileResp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(fileResp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("panel download file read: %w", err)
	}
	if int64(len(body)) > maxBytes {
		return nil, ErrTooLarge
	}
	return body, nil
}
