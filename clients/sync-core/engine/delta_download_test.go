package engine

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/config"
)

// blockServer serves one file for a delta download: its block hashes, its
// ranges (or, with fullRanges, the whole file for every range, as a server
// that ignores Range does), and the file.
type blockServer struct {
	content    string
	blockSize  int
	fullRanges bool
	ranges     int
	blocksOf   string // the content the block list describes (content when empty)
}

func (b *blockServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/api/v1/sync/files/s/hash":
		resp := api.BlockHashResponse{Size: int64(len(b.content)), Hash: sum(b.content), BlockSize: int64(b.blockSize)}
		blocks := b.content
		if b.blocksOf != "" {
			blocks = b.blocksOf
		}
		for off := 0; off < len(blocks); off += b.blockSize {
			end := min(off+b.blockSize, len(blocks))
			resp.Blocks = append(resp.Blocks, api.BlockHash{Offset: int64(off), Size: int64(end - off), StrongHash: fmt.Sprintf("%x", sha256.Sum256([]byte(blocks[off:end])))})
		}
		_ = json.NewEncoder(w).Encode(resp)
	case r.Header.Get("Range") != "" && !b.fullRanges:
		b.ranges++
		var from, to int
		_, _ = fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &from, &to)
		w.Header().Set("Content-Range", "bytes "+strconv.Itoa(from)+"-"+strconv.Itoa(to)+"/"+strconv.Itoa(len(b.content)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = io.WriteString(w, b.content[from:min(to+1, len(b.content))])
	default:
		_, _ = io.WriteString(w, b.content)
	}
}

func deltaEnv(t *testing.T, b *blockServer, local string) (remoteDeleteEnv, string) {
	t.Helper()
	r := newRemoteDeleteEnv(t)
	f := &fakeNos{} // only for withServer's setup
	withServer(t, r, f)
	srv := httptest.NewServer(b)
	t.Cleanup(srv.Close)
	_ = r.e.cfg.Update(func(c *config.Config) { c.ServerURL = srv.URL })
	r.e.webdav, r.e.apiClient = api.NewWebDAVClient(r.e.cfg), api.NewClient(r.e.cfg)
	return r, r.write("big.bin", local)
}

// Every block of the server's file is here, in another order: that is not
// "identical", the file is rebuilt (pre-v1 #75: it was left as it was).
func TestDeltaDownloadRebuildsWhenAllBlocksAreHere(t *testing.T) {
	b := &blockServer{content: "BBBBAAAACCCC", blockSize: 4}
	r, local := deltaEnv(t, b, "AAAABBBBCCCC")
	if err := r.e.deltaDownload("s", "docs", "big.bin", local); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(local); string(got) != b.content {
		t.Fatalf("local %q, want the server's %q", got, b.content)
	}
}

// A server that answers a range with the whole file (200) gives no block:
// the delta stops and the whole file is downloaded (pre-v1 #75: the whole
// body was taken as the block, and the file came out wrong).
func TestDeltaDownloadNeedsPartialContent(t *testing.T) {
	b := &blockServer{content: "AAAAXXXXCCCC", blockSize: 4, fullRanges: true}
	r, local := deltaEnv(t, b, "AAAABBBBCCCC")
	if err := r.e.deltaDownload("s", "docs", "big.bin", local); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(local); string(got) != b.content {
		t.Fatalf("local %q, want %q", got, b.content)
	}
}

// The rebuilt file must hash to the server's file: a block list that says
// everything is here while the file's hash says otherwise (a file changed
// between the two, a stale list) ends in a whole download (pre-v1 #75: the
// result was never checked).
func TestDeltaDownloadChecksTheResult(t *testing.T) {
	b := &blockServer{content: "AAAAXXXXCCCC", blockSize: 4, blocksOf: "AAAABBBBCCCC"}
	r, local := deltaEnv(t, b, "AAAABBBBCCCC")
	if err := r.e.deltaDownload("s", "docs", "big.bin", local); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(local); string(got) != b.content {
		t.Fatalf("local %q, want %q", got, b.content)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(local), "*.nstmp")); len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
}
