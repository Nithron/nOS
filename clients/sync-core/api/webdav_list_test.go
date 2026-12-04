package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"nos/clients/sync-core/config"
)

// List reads one level of a folder as nOS's WebDAV writes it (propstat,
// escaped hrefs, the folder itself first), names with # and spaces kept.
func TestWebDAVListReadsOneLevel(t *testing.T) {
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.Method + " " + r.URL.EscapedPath() + " " + r.Header.Get("Depth")
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?>
<D:multistatus xmlns:D="DAV:">
 <D:response><D:href>/dav/s1/Photos%202024/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop></D:propstat></D:response>
 <D:response><D:href>/dav/s1/Photos%202024/Trip%20%231/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype><D:getlastmodified>Wed, 03 Dec 2026 10:00:00 GMT</D:getlastmodified></D:prop></D:propstat></D:response>
 <D:response><D:href>/dav/s1/Photos%202024/a%25.jpg</D:href><D:propstat><D:prop><D:resourcetype/><D:getcontentlength>42</D:getcontentlength><D:getetag>"e1"</D:getetag></D:prop></D:propstat></D:response>
 <D:response><D:href>/dav/s1/Photos%202024/Trip%20%231/deeper.jpg</D:href><D:propstat><D:prop><D:getcontentlength>1</D:getcontentlength></D:prop></D:propstat></D:response>
</D:multistatus>`)
	}))
	defer srv.Close()
	cfg, err := config.LoadFrom(filepath.Join(t.TempDir(), "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = cfg.Update(func(c *config.Config) { c.ServerURL, c.DeviceToken = srv.URL, "nos_dt_x" })

	items, err := NewWebDAVClient(cfg).List(context.Background(), "s1", "Photos 2024")
	if err != nil {
		t.Fatal(err)
	}
	if asked != "PROPFIND /dav/s1/Photos%202024/ 1" {
		t.Fatalf("asked %q", asked)
	}
	if len(items) != 2 {
		t.Fatalf("items: %+v", items)
	}
	trip, file := items[0], items[1]
	if trip.Path != "Trip #1" || !trip.IsDir || trip.ModTime.IsZero() {
		t.Errorf("folder: %+v", trip)
	}
	if file.Path != "a%.jpg" || file.IsDir || file.Size != 42 || file.ETag != `"e1"` {
		t.Errorf("file: %+v", file)
	}
}

// A refusal is an error, not an empty folder.
func TestWebDAVListRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer srv.Close()
	cfg, _ := config.LoadFrom(filepath.Join(t.TempDir(), "c.json"))
	_ = cfg.Update(func(c *config.Config) { c.ServerURL, c.DeviceToken = srv.URL, "nos_dt_x" })
	if _, err := NewWebDAVClient(cfg).List(context.Background(), "s1", ""); err == nil {
		t.Fatal("a 403 read as a folder")
	}
}
