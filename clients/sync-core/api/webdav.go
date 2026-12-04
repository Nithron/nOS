// Package api provides WebDAV client functionality.
package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"nos/clients/sync-core/config"
)

// WebDAVClient provides WebDAV file operations.
type WebDAVClient struct {
	cfg        *config.Config
	httpClient *http.Client
}

// UseThrottle sends every transfer through t (the bandwidth limit).
func (c *WebDAVClient) UseThrottle(t *Throttle) {
	c.httpClient.Transport = t.Wrap(c.httpClient.Transport)
}

// NewWebDAVClient creates a new WebDAV client.
func NewWebDAVClient(cfg *config.Config) *WebDAVClient {
	return &WebDAVClient{
		cfg: cfg,
		// No limit on a whole transfer: doIdle gives a request up when no
		// bytes move for transferIdleTimeout (pre-v1 #71).
		httpClient: &http.Client{
			Transport: &http.Transport{
				MaxIdleConns:          10,
				IdleConnTimeout:       90 * time.Second,
				DisableCompression:    true, // Don't compress, we handle our own
				ResponseHeaderTimeout: 30 * time.Second,
				ExpectContinueTimeout: 1 * time.Second,
				TLSClientConfig:       tlsConfig(cfg.GetServerKeySHA256()),
			},
		},
	}
}

// buildURL constructs the WebDAV URL for a share and path. Every segment is
// escaped: a name may contain #, ?, % or spaces, which used to cut the URL
// short ("Invoice #12.pdf" and "Invoice #13.pdf" both went to "Invoice ")
// or make it invalid ("100%.txt").
func (w *WebDAVClient) buildURL(shareID, path string) string {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return fmt.Sprintf("%s/dav/%s/%s", w.cfg.GetServerURL(), url.PathEscape(shareID), strings.Join(segments, "/"))
}

// doRequest performs an authenticated WebDAV request.
func (w *WebDAVClient) doRequest(ctx context.Context, method, url string, body io.Reader, headers map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}

	// Set auth header
	if tok := w.cfg.GetDeviceToken(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	// Set additional headers
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	req.Header.Set("User-Agent", "NithronSync/1.0.0")

	return doIdle(w.httpClient, req, transferIdleTimeout)
}

// Download downloads a file from the server.
func (w *WebDAVClient) Download(ctx context.Context, shareID, remotePath, localPath string) error {
	url := w.buildURL(shareID, remotePath)

	resp, err := w.doRequest(ctx, "GET", url, nil, nil)
	if err != nil {
		return fmt.Errorf("download request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed with status %d", resp.StatusCode)
	}

	// Create parent directories
	if err := os.MkdirAll(filepath.Dir(localPath), 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// Create temp file for atomic write
	tmpPath := localPath + ".nstmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}

	_, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()

	if copyErr != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to write file: %w", copyErr)
	}
	if closeErr != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to close file: %w", closeErr)
	}

	// Atomic rename
	if err := os.Rename(tmpPath, localPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	// Set modification time if available
	if lastMod := resp.Header.Get("Last-Modified"); lastMod != "" {
		if t, err := http.ParseTime(lastMod); err == nil {
			_ = os.Chtimes(localPath, t, t) // the content is what matters
		}
	}

	return nil
}

// DownloadRange downloads a range of bytes from a file.
func (w *WebDAVClient) DownloadRange(ctx context.Context, shareID, remotePath string, offset, length int64) ([]byte, error) {
	url := w.buildURL(shareID, remotePath)

	headers := map[string]string{
		"Range": fmt.Sprintf("bytes=%d-%d", offset, offset+length-1),
	}

	resp, err := w.doRequest(ctx, "GET", url, nil, headers)
	if err != nil {
		return nil, fmt.Errorf("download range request failed: %w", err)
	}
	defer resp.Body.Close()

	// Only the range: a server that ignores Range answers 200 with the
	// whole file, which was taken as the block (pre-v1 #75).
	if resp.StatusCode != http.StatusPartialContent {
		return nil, fmt.Errorf("download range failed with status %d (want 206)", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, length+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != length {
		return nil, fmt.Errorf("download range: got %d bytes, want %d", len(data), length)
	}
	return data, nil
}

// Upload uploads a file to the server.
// ErrChanged: the server's file isn't the version a conditional change
// named; another device changed it (pre-v1 #70).
var ErrChanged = errors.New("the file changed on the server since this device last synced it")

// Precondition is what a change requires of the server's file. nosd
// refuses with 412 when it doesn't hold.
type Precondition struct {
	Hash   string // the SHA-256 of the version this device last synced
	Absent bool   // the file must not exist yet
}

func (p Precondition) set(headers map[string]string) {
	if p.Hash != "" {
		headers["X-Nos-If-Hash"] = p.Hash
	}
	if p.Absent {
		headers["If-None-Match"] = "*"
	}
}

// Upload sends a file unconditionally.
func (w *WebDAVClient) Upload(ctx context.Context, shareID, localPath, remotePath string) error {
	return w.UploadIf(ctx, shareID, localPath, remotePath, Precondition{})
}

// UploadIf sends a file if the server's copy meets cond (ErrChanged if not).
func (w *WebDAVClient) UploadIf(ctx context.Context, shareID, localPath, remotePath string, cond Precondition) error {
	err := w.put(ctx, shareID, localPath, remotePath, cond)
	// 409: a parent folder doesn't exist yet (a file can be queued before
	// its folder); make the folders and try once more.
	if errors.Is(err, errParentMissing) {
		if dir := path.Dir(strings.Trim(remotePath, "/")); dir != "." {
			if err := w.MkdirAll(ctx, shareID, dir); err != nil {
				return err
			}
		}
		err = w.put(ctx, shareID, localPath, remotePath, cond)
	}
	return err
}

var errParentMissing = errors.New("the parent folder doesn't exist on the server")

func (w *WebDAVClient) put(ctx context.Context, shareID, localPath, remotePath string, cond Precondition) error {
	url := w.buildURL(shareID, remotePath)

	f, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return fmt.Errorf("failed to stat file: %w", err)
	}

	headers := map[string]string{
		"Content-Type":   "application/octet-stream",
		"Content-Length": strconv.FormatInt(stat.Size(), 10),
	}
	cond.set(headers)

	resp, err := w.doRequest(ctx, "PUT", url, f, headers)
	if err != nil {
		return fmt.Errorf("upload request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusConflict {
		return errParentMissing
	}
	if resp.StatusCode == http.StatusPreconditionFailed {
		return ErrChanged
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("upload failed with status %d: %s", resp.StatusCode, string(body))
	}

	return nil
}

// Delete deletes a file or directory from the server.
func (w *WebDAVClient) Delete(ctx context.Context, shareID, remotePath string) error {
	return w.DeleteIf(ctx, shareID, remotePath, Precondition{})
}

// DeleteIf deletes a file if the server's copy meets cond (ErrChanged if not).
func (w *WebDAVClient) DeleteIf(ctx context.Context, shareID, remotePath string, cond Precondition) error {
	url := w.buildURL(shareID, remotePath)
	headers := map[string]string{}
	cond.set(headers)

	resp, err := w.doRequest(ctx, "DELETE", url, nil, headers)
	if err != nil {
		return fmt.Errorf("delete request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusPreconditionFailed {
		return ErrChanged
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("delete failed with status %d", resp.StatusCode)
	}

	return nil
}

// Mkdir creates a directory on the server.
func (w *WebDAVClient) Mkdir(ctx context.Context, shareID, remotePath string) error {
	url := w.buildURL(shareID, remotePath)

	resp, err := w.doRequest(ctx, "MKCOL", url, nil, nil)
	if err != nil {
		return fmt.Errorf("mkdir request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusMethodNotAllowed {
		return fmt.Errorf("mkdir failed with status %d", resp.StatusCode)
	}

	return nil
}

// MkdirAll creates a directory and all parent directories.
func (w *WebDAVClient) MkdirAll(ctx context.Context, shareID, remotePath string) error {
	parts := strings.Split(strings.Trim(remotePath, "/"), "/")
	current := ""

	for _, part := range parts {
		current = current + "/" + part
		if err := w.Mkdir(ctx, shareID, current); err != nil {
			// Ignore errors for existing directories
			continue
		}
	}

	return nil
}

// Exists checks if a file or directory exists.
func (w *WebDAVClient) Exists(ctx context.Context, shareID, remotePath string) (bool, error) {
	url := w.buildURL(shareID, remotePath)

	resp, err := w.doRequest(ctx, "HEAD", url, nil, nil)
	if err != nil {
		return false, fmt.Errorf("exists check failed: %w", err)
	}
	defer resp.Body.Close()

	return resp.StatusCode == http.StatusOK, nil
}
