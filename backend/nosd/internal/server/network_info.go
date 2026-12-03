package server

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// Where an interface's gateway and DNS servers are read: the kernel's
// routing table, and systemd-networkd's state for the link (what DHCP gave,
// or the static settings).
var (
	procRoute     = "/proc/net/route"
	netifLinksDir = "/run/systemd/netif/links"
)

// defaultGateway is the IPv4 default route's gateway on iface, or "".
func defaultGateway(iface string) string {
	f, err := os.Open(procRoute)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		// Iface Destination Gateway Flags ... Mask
		if len(fields) < 8 || fields[0] != iface || fields[1] != "00000000" || fields[7] != "00000000" {
			continue
		}
		b, err := hex.DecodeString(fields[2])
		if err != nil || len(b) != 4 {
			continue
		}
		ip := make(net.IP, 4)
		binary.BigEndian.PutUint32(ip, binary.LittleEndian.Uint32(b))
		if !ip.IsUnspecified() {
			return ip.String()
		}
	}
	return ""
}

// linkDNS is the DNS servers systemd-networkd uses on the link.
func linkDNS(index int) []string {
	b, err := os.ReadFile(filepath.Join(netifLinksDir, fmt.Sprint(index)))
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(line, "DNS="); ok {
			for _, d := range strings.Fields(v) {
				if net.ParseIP(d) != nil {
					out = append(out, d)
				}
			}
		}
	}
	return out
}

// fillRoutes adds the interface's gateway and DNS servers.
func fillRoutes(ni *NetworkInterface, iface net.Interface) {
	ni.Gateway = defaultGateway(iface.Name)
	ni.DNS = linkDNS(iface.Index)
}
