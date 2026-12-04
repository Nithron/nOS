package api

// One folder level of a share, read with PROPFIND (pre-v1 F-13: the desktop
// app's folder tree, and a folder chosen again coming down).

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

// RemoteFileInfo is one file or folder in a share on nOS.
type RemoteFileInfo struct {
	Path    string // its name in the folder listed
	Size    int64
	ModTime time.Time
	IsDir   bool
	ETag    string
}

type davMultistatus struct {
	Responses []davResponse `xml:"DAV: response"`
}

type davResponse struct {
	Href     string    `xml:"DAV: href"`
	Length   string    `xml:"DAV: propstat>prop>getcontentlength"`
	Modified string    `xml:"DAV: propstat>prop>getlastmodified"`
	ETag     string    `xml:"DAV: propstat>prop>getetag"`
	Folder   *struct{} `xml:"DAV: propstat>prop>resourcetype>collection"`
	// Some servers leave out propstat.
	BareLength string    `xml:"DAV: getcontentlength"`
	BareFolder *struct{} `xml:"DAV: resourcetype>collection"`
}

const listMaxBody = 32 << 20

// List reads what is directly in the folder remotePath of a share.
func (w *WebDAVClient) List(ctx context.Context, shareID, remotePath string) ([]RemoteFileInfo, error) {
	dirURL := strings.TrimSuffix(w.buildURL(shareID, remotePath), "/") + "/"
	self, err := url.Parse(dirURL)
	if err != nil {
		return nil, err
	}
	body := `<?xml version="1.0" encoding="utf-8"?><D:propfind xmlns:D="DAV:"><D:prop>` +
		`<D:getlastmodified/><D:getcontentlength/><D:resourcetype/><D:getetag/></D:prop></D:propfind>`
	resp, err := w.doRequest(ctx, "PROPFIND", dirURL, strings.NewReader(body), map[string]string{"Content-Type": "application/xml", "Depth": "1"})
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", remotePath, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMultiStatus {
		return nil, fmt.Errorf("list %s: the server answered %d", remotePath, resp.StatusCode)
	}
	var ms davMultistatus
	if err := xml.NewDecoder(io.LimitReader(resp.Body, listMaxBody)).Decode(&ms); err != nil {
		return nil, fmt.Errorf("list %s: %w", remotePath, err)
	}
	selfPath := strings.TrimSuffix(self.Path, "/")
	var items []RemoteFileInfo
	for _, r := range ms.Responses {
		u, err := url.Parse(strings.TrimSpace(r.Href))
		if err != nil {
			continue
		}
		p := strings.TrimSuffix(u.Path, "/")
		if p == selfPath || path.Dir(p) != selfPath {
			continue // the folder itself, or not directly in it
		}
		info := RemoteFileInfo{Path: path.Base(p), IsDir: r.Folder != nil || r.BareFolder != nil, ETag: r.ETag}
		length := r.Length
		if length == "" {
			length = r.BareLength
		}
		info.Size, _ = strconv.ParseInt(strings.TrimSpace(length), 10, 64)
		if t, err := http.ParseTime(strings.TrimSpace(r.Modified)); err == nil {
			info.ModTime = t
		}
		items = append(items, info)
	}
	return items, nil
}
