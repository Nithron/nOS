package engine

import "testing"

// A failed file leads with a plain sentence; the raw error follows it in
// the window (pre-v1 #79, the nithron-site review).
func TestPlainReason(t *testing.T) {
	cases := []struct{ op, raw, want string }{
		{"upload", "upload failed with status 507: Insufficient Storage", "nOS has no space left on this share."},
		{"upload", "upload failed with status 413: ", "The file is larger than nOS accepts."},
		{"upload", "upload failed with status 401: ", "nOS did not accept this device. Pair it again if this lasts."},
		{"upload", "upload failed with status 403: ", "This device may not change that file on nOS."},
		{"download", "download failed with status 404", "The file is no longer on nOS."},
		{"upload", "the parent folder doesn't exist on the server", "Its folder is not on nOS yet."},
		{"upload", "the file changed on the server since this device last synced it", "The file changed on nOS while this computer was sending it."},
		{"upload", "upload failed with status 423: ", "The file is locked on nOS."},
		{"delete_remote", "delete failed with status 502", "nOS ran into a problem with this file."},
		{"download", "failed to write file: write /s/a.iso: no space left on device", "This computer has no space left for the file."},
		{"download", "failed to rename temp file: rename a b: permission denied", "This computer would not let NithronSync write the file."},
		{"upload", "failed to open file: open /s/a.txt: permission denied", "This computer would not let NithronSync read the file."},
		{"upload", "failed to open file: open C:\\s\\a.xlsx: The process cannot access the file because it is being used by another process.", "Another program has the file open."},
		{"upload", "failed to open file: open /s/a.txt: no such file or directory", "The file was moved or deleted before it was sent."},
		{"upload", `upload request failed: Put "https://nas/x": dial tcp 10.0.0.2:443: connect: connection refused`, "nOS could not be reached."},
		{"download", "download request failed: no data moved for 2m0s: context canceled", "nOS could not be reached."},
		{"upload", "the server's TLS key doesn't match the one this device was paired with", "nOS's key is not the one this device was paired with. Pair it again."},
		{"download", `unsafe path from the server: "../x"`, "nOS sent a name this computer cannot use safely."},
		{"upload", "something nobody expected", "NithronSync tried several times; the error below says why."},
	}
	for _, c := range cases {
		if got := PlainReason(c.op, c.raw); got != c.want {
			t.Errorf("%s %q: %q, want %q", c.op, c.raw, got, c.want)
		}
	}
}
