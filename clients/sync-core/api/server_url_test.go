package api

import (
	"strings"
	"testing"
)

// Tokens only cross a network encrypted: a pairing link or a server address
// with http:// is refused, except to this computer itself (loopback), where
// nothing crosses a network (pre-v1 #77: http:// was taken, and the device
// and refresh tokens went over the network in clear text).
func TestServerAddressMustBeEncrypted(t *testing.T) {
	for addr, ok := range map[string]bool{
		"https://nas.local":        true,
		"https://192.168.1.10:443": true,
		"http://127.0.0.1:19000":   true,
		"http://localhost:9000":    true,
		"http://[::1]:9000":        true,
		"http://192.168.1.10":      false,
		"http://nas.local":         false,
		"http://127.0.0.1.evil.io": false,
		"ftp://nas.local":          false,
		"https://":                 false,
		"":                         false,
	} {
		if err := CheckServerURL(addr); (err == nil) != ok {
			t.Errorf("%q: %v", addr, err)
		}
	}
	_, err := ParsePairingLink("nos://sync?server=http://192.168.1.10&token=nos_dt_x")
	if err == nil || !strings.Contains(err.Error(), "https://") {
		t.Fatalf("an http:// pairing link: %v", err)
	}
	if _, err := ParsePairingLink("nos://sync?server=https://192.168.1.10&token=nos_dt_x"); err != nil {
		t.Fatalf("an https:// pairing link: %v", err)
	}
}
