// Package api provides the HTTP client for communicating with nOS server.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"nos/clients/sync-core/config"
)

// Client is the API client for nOS sync endpoints.
type Client struct {
	cfg        *config.Config
	httpClient *http.Client
	baseURL    string
	mu         sync.RWMutex
	// refreshMu makes token refreshes one at a time: requests that got a
	// 401 together refresh once (pre-v1 #89).
	refreshMu sync.Mutex

	// Token refresh callback
	onTokenRefresh func(deviceToken, refreshToken string)
}

// NewClient creates a new API client.
func NewClient(cfg *config.Config) *Client {
	return &Client{
		cfg: cfg,
		// Requests are given up when no bytes move for transferIdleTimeout,
		// not after a fixed time: a delta upload can carry 64 MiB (pre-v1
		// #71).
		httpClient: &http.Client{
			Transport: &http.Transport{
				MaxIdleConns:       10,
				IdleConnTimeout:    90 * time.Second,
				DisableCompression: false,
				DisableKeepAlives:  false,
				MaxConnsPerHost:    10,
				TLSClientConfig:    tlsConfig(cfg.GetServerKeySHA256()),
			},
		},
		baseURL: cfg.GetServerURL(),
	}
}

// UseThrottle sends every request and answer through t (the bandwidth
// limit).
func (c *Client) UseThrottle(t *Throttle) {
	c.httpClient.Transport = t.Wrap(c.httpClient.Transport)
}

// SetTokenRefreshCallback sets the callback for token refresh events.
func (c *Client) SetTokenRefreshCallback(fn func(deviceToken, refreshToken string)) {
	c.mu.Lock()
	c.onTokenRefresh = fn
	c.mu.Unlock()
}

// request makes an authenticated HTTP request.
func (c *Client) request(ctx context.Context, method, path string, body interface{}, result interface{}) error {
	return c.doRequest(ctx, method, path, body, result, true)
}

// doRequest refreshes the token and retries once on a 401. (It retried
// for as long as the server said 401, so an endpoint that refused the
// token made the client refresh it several times a second, forever.)
func (c *Client) doRequest(ctx context.Context, method, path string, body interface{}, result interface{}, mayRefresh bool) error {
	c.mu.RLock()
	baseURL := c.baseURL
	c.mu.RUnlock()

	if baseURL == "" {
		baseURL = c.cfg.GetServerURL()
	}

	fullURL := baseURL + path

	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("failed to marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "NithronSync/1.0.0")

	// The device token from pairing. (The client sent an "access token"
	// that nosd never issues, so no request was ever authenticated.)
	sent := c.cfg.GetDeviceToken()
	if sent != "" {
		req.Header.Set("Authorization", "Bearer "+sent)
	}

	// Execute request
	resp, err := doIdle(c.httpClient, req, transferIdleTimeout)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	// Handle 401 - try to refresh token
	if resp.StatusCode == http.StatusUnauthorized && mayRefresh {
		if err := c.refreshAfter(ctx, sent); err != nil {
			return fmt.Errorf("authentication failed: %w", err)
		}
		return c.doRequest(ctx, method, path, body, result, false)
	}

	// Read response body
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response: %w", err)
	}

	// Handle errors
	if resp.StatusCode >= 400 {
		var body struct {
			Error APIError `json:"error"`
		}
		if err := json.Unmarshal(respBody, &body); err != nil || body.Error.Code == "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(respBody))
		}
		body.Error.Status = resp.StatusCode
		return &body.Error
	}

	// Parse result
	if result != nil && len(respBody) > 0 {
		if err := json.Unmarshal(respBody, result); err != nil {
			return fmt.Errorf("failed to parse response: %w", err)
		}
	}

	return nil
}

// refreshAfter refreshes the tokens after nosd refused rejected, unless
// another request already did (its new token is then used). Refresh tokens
// rotate: two requests refused together each refreshed with the same one,
// the second with a token already spent, and could leave the older pair
// saved (pre-v1 #89).
func (c *Client) refreshAfter(ctx context.Context, rejected string) error {
	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()
	if cur := c.cfg.GetDeviceToken(); cur != "" && cur != rejected {
		return nil
	}
	return c.refreshToken(ctx)
}

// refreshToken gets a new device and refresh token pair (callers hold
// refreshMu).
func (c *Client) refreshToken(ctx context.Context) error {
	refreshToken := c.cfg.GetRefreshToken()
	deviceID := c.cfg.DeviceID

	if refreshToken == "" {
		return fmt.Errorf("no refresh token available")
	}

	req := TokenRefreshRequest{
		RefreshToken: refreshToken,
		DeviceID:     deviceID,
	}

	var resp TokenRefreshResponse
	// Use device token for refresh request
	fullURL := c.cfg.GetServerURL() + "/api/v1/sync/devices/refresh"

	data, err := json.Marshal(req)
	if err != nil {
		return err
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", fullURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("User-Agent", "NithronSync/1.0.0")

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return fmt.Errorf("token refresh failed with status %d", httpResp.StatusCode)
	}

	if err := json.NewDecoder(httpResp.Body).Decode(&resp); err != nil {
		return err
	}

	// Update tokens
	if resp.DeviceToken == "" {
		return fmt.Errorf("token refresh returned no device token")
	}
	if err := c.cfg.SetTokens(resp.DeviceToken, resp.RefreshToken); err != nil {
		return err
	}

	// Notify callback
	c.mu.RLock()
	callback := c.onTokenRefresh
	c.mu.RUnlock()
	if callback != nil {
		callback(resp.DeviceToken, resp.RefreshToken)
	}

	return nil
}

// APIError is nosd's typed error ({"error": {"code", "message"}}).
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"-"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Request/Response types

// TokenRefreshRequest is the request body for token refresh.
type TokenRefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
	DeviceID     string `json:"device_id"`
}

// TokenRefreshResponse is nosd's answer to a refresh (pkg/sync
// DeviceRefreshResponse).
type TokenRefreshResponse struct {
	DeviceToken  string `json:"device_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresAt    string `json:"expires_at"`
}

// The types below are nosd's wire format (backend/nosd/pkg/sync/types.go).
// (They were written against another API: share "id" for "share_id",
// "mod_time" for "mtime", "content_hash" for "hash", a bare list of shares
// for {"shares": [...]}, change "action"s nosd doesn't send, so nothing the
// server returned decoded.)

// SyncShare is a share this device may sync.
type SyncShare struct {
	ID          string `json:"share_id"`
	Name        string `json:"share_name"`
	Path        string `json:"share_path"`
	SyncEnabled bool   `json:"sync_enabled"`
	TotalSize   int64  `json:"total_size"`
	FileCount   int64  `json:"file_count"`
	// ExcludePatterns is what the server leaves alone in this share, and
	// MaxSyncSize the largest file that syncs (0: no limit); pre-v1 #81.
	ExcludePatterns []string `json:"exclude_patterns,omitempty"`
	MaxSyncSize     int64    `json:"max_sync_size,omitempty"`
	// ReadOnly: the user may only read the share; local changes aren't
	// sent (pre-v1 #85).
	ReadOnly bool `json:"read_only,omitempty"`
}

// Change types nosd reports.
const (
	ChangeCreate = "create"
	ChangeModify = "modify"
	ChangeDelete = "delete"
	ChangeRename = "rename"
)

// FileChange is one change on the server.
type FileChange struct {
	Path    string    `json:"path"`
	Type    string    `json:"type"` // ChangeCreate, ...
	Size    int64     `json:"size"`
	MTime   time.Time `json:"mtime"`
	Hash    string    `json:"hash,omitempty"`     // SHA-256, when nosd has it
	OldPath string    `json:"old_path,omitempty"` // for renames
	IsDir   bool      `json:"is_dir"`
}

// ChangesResponse is a page of changes after a cursor.
type ChangesResponse struct {
	Changes []FileChange `json:"changes"`
	Cursor  string       `json:"cursor"`
	HasMore bool         `json:"has_more"`
}

// BlockHash is one block of the server's copy of a file.
type BlockHash struct {
	Offset     int64  `json:"offset"`
	Size       int64  `json:"size"`
	StrongHash string `json:"hash"` // SHA-256
	WeakHash   uint32 `json:"weak"` // Adler-32
}

// BlockHashResponse is the server's blocks of a file. BlockSize is the
// server's choice (it doesn't take the client's).
type BlockHashResponse struct {
	Path      string      `json:"path"`
	Size      int64       `json:"size"`
	Hash      string      `json:"hash"`
	BlockSize int64       `json:"block_size"`
	Blocks    []BlockHash `json:"blocks"`
}

// API Methods

// ListShares returns the shares this device may sync.
func (c *Client) ListShares(ctx context.Context) ([]SyncShare, error) {
	var resp struct {
		Shares []SyncShare `json:"shares"`
	}
	err := c.request(ctx, "GET", "/api/v1/sync/shares", nil, &resp)
	return resp.Shares, err
}

// GetChanges returns file changes since the given cursor.
func (c *Client) GetChanges(ctx context.Context, shareID, cursor string, limit int) (*ChangesResponse, error) {
	path := fmt.Sprintf("/api/v1/sync/changes?share_id=%s&limit=%d",
		url.QueryEscape(shareID), limit)
	if cursor != "" {
		path += "&cursor=" + url.QueryEscape(cursor)
	}

	var resp ChangesResponse
	err := c.request(ctx, "GET", path, nil, &resp)
	return &resp, err
}

// GetBlockHashes returns block hashes for delta sync.
func (c *Client) GetBlockHashes(ctx context.Context, shareID, path string, blockSize int) (*BlockHashResponse, error) {
	reqPath := fmt.Sprintf("/api/v1/sync/files/%s/hash", url.QueryEscape(shareID))

	body := map[string]interface{}{
		"path":       path,
		"block_size": blockSize,
	}

	var resp BlockHashResponse
	err := c.request(ctx, "POST", reqPath, body, &resp)
	return &resp, err
}

// DeltaOp is one step of a delta upload: copy Size bytes at Offset of the
// server's current file, or new Data.
type DeltaOp struct {
	Offset int64  `json:"offset,omitempty"`
	Size   int64  `json:"size,omitempty"`
	Data   []byte `json:"data,omitempty"`
}

// UploadDelta rebuilds path on the server from its current content and ops;
// sha256Hex is what the result must hash to (the server refuses otherwise).
// baseSHA256, when known, is the server version the ops were made against:
// if the file changed since, the server refuses and this returns ErrChanged
// (pre-v1 #70).
func (c *Client) UploadDelta(ctx context.Context, shareID, path, sha256Hex, baseSHA256 string, ops []DeltaOp) error {
	reqPath := fmt.Sprintf("/api/v1/sync/files/%s/delta", url.QueryEscape(shareID))
	body := map[string]any{"path": path, "sha256": sha256Hex, "ops": ops}
	if baseSHA256 != "" {
		body["base_sha256"] = baseSHA256
	}
	err := c.request(ctx, "POST", reqPath, body, nil)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusPreconditionFailed {
		return ErrChanged
	}
	return err
}

// FileVersion is one side of a conflict.
type FileVersion struct {
	Hash     string    `json:"hash"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// ConflictReport tells nOS about a conflict this device kept both versions
// of: Path holds nOS's version, CopyPath this device's (pre-v1 #82).
type ConflictReport struct {
	ShareID       string      `json:"share_id"`
	Path          string      `json:"path"`
	CopyPath      string      `json:"copy_path"`
	LocalVersion  FileVersion `json:"local_version"`
	RemoteVersion FileVersion `json:"remote_version"`
}

// ReportConflict records a conflict on nOS, where the user's devices and
// the web interface list it and a choice acts on the two files.
func (c *Client) ReportConflict(ctx context.Context, report ConflictReport) error {
	return c.request(ctx, "POST", "/api/v1/sync/conflicts", report, nil)
}

// FileMetadata is the server's description of a file (its SHA-256 among it).
func (c *Client) FileMetadata(ctx context.Context, shareID, path string) (*FileChange, error) {
	reqPath := fmt.Sprintf("/api/v1/sync/files/%s/metadata?path=%s", url.QueryEscape(shareID), url.QueryEscape(path))
	var meta FileChange
	if err := c.request(ctx, "GET", reqPath, nil, &meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

// HealthCheck checks if the server is reachable.
func (c *Client) HealthCheck(ctx context.Context) error {
	return c.request(ctx, "GET", "/api/v1/health", nil, nil)
}
