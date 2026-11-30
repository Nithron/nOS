package api

import (
	"errors"
	"net"
	"net/url"
)

// ErrUnencryptedServer: a server address with http:// to another computer.
var ErrUnencryptedServer = errors.New("an unencrypted server address (http://): use the https:// address of nOS, so the device's tokens don't cross the network in clear text")

// CheckServerURL accepts an https:// server address with a host, and
// http:// only to this computer (loopback), where nothing crosses a network
// (pre-v1 #77: pairing took http://, and the device and refresh tokens went
// over the network in clear text).
func CheckServerURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return errors.New("no server address: it starts with https://")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if isLoopback(u.Hostname()) {
			return nil
		}
		return ErrUnencryptedServer
	}
	return errors.New("not a server address: it starts with https://")
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
