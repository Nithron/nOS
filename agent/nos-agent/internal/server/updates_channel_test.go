package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

const sampleSource = `Types: deb
URIs: https://nos.nithron.com/apt
Suites: stable
Components: main
Signed-By: /usr/share/keyrings/nos-archive-keyring.asc
`

func channelRequest(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	handleUpdatesChannel(rec, httptest.NewRequest(http.MethodPost, "/v1/updates/channel", bytes.NewBufferString(body)))
	return rec
}

func withSource(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "nos.sources")
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old := nosAptSource
	nosAptSource = path
	t.Cleanup(func() { nosAptSource = old })
	return path
}

func TestUpdatesChannelSwitchesTheSuite(t *testing.T) {
	path := withSource(t, sampleSource)

	rec := channelRequest(t, `{"channel":"beta"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var resp UpdatesChannelResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if !resp.Source {
		t.Fatal("source not reported")
	}
	got, _ := os.ReadFile(path)
	want := bytes.Replace([]byte(sampleSource), []byte("Suites: stable"), []byte("Suites: beta"), 1)
	if !bytes.Equal(got, want) {
		t.Fatalf("file now:\n%s\nwant:\n%s", got, want)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("mode %v, want 0644", info.Mode().Perm())
	}

	channelRequest(t, `{"channel":"stable"}`)
	if got, _ := os.ReadFile(path); string(got) != sampleSource {
		t.Fatalf("back to stable:\n%s", got)
	}
}

func TestUpdatesChannelWithoutSourceChangesNothing(t *testing.T) {
	path := withSource(t, "")
	rec := channelRequest(t, `{"channel":"beta"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var resp UpdatesChannelResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Source {
		t.Fatal("reported a source that doesn't exist")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("created a source file")
	}
}

func TestUpdatesChannelRejects(t *testing.T) {
	withSource(t, sampleSource)
	for _, body := range []string{`{"channel":"nightly"}`, `{"channel":"stable\nURIs: http://evil"}`, `not json`} {
		if rec := channelRequest(t, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%q: status %d, want 400", body, rec.Code)
		}
	}
	withSource(t, "Types: deb\nURIs: https://nos.nithron.com/apt\n")
	if rec := channelRequest(t, `{"channel":"beta"}`); rec.Code != http.StatusInternalServerError {
		t.Errorf("source without Suites: status %d, want 500", rec.Code)
	}
}
