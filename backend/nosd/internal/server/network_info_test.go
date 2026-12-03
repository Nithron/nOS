package server

import (
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestInterfaceGatewayAndDNS(t *testing.T) {
	dir := t.TempDir()
	oldRoute, oldLinks := procRoute, netifLinksDir
	t.Cleanup(func() { procRoute, netifLinksDir = oldRoute, oldLinks })
	procRoute = filepath.Join(dir, "route")
	netifLinksDir = filepath.Join(dir, "links")
	route := "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n" +
		"enp1s0\t0001A8C0\t00000000\t0001\t0\t0\t100\t00FFFFFF\t0\t0\t0\n" +
		"enp1s0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n" +
		"enp2s0\t00000000\t0100000A\t0003\t0\t0\t100\t00000000\t0\t0\t0\n"
	if err := os.WriteFile(procRoute, []byte(route), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(netifLinksDir, 0o755)
	if err := os.WriteFile(filepath.Join(netifLinksDir, "2"), []byte("ADMIN_STATE=configured\nDNS=192.168.1.1 9.9.9.9 bogus\nNTP=\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var ni NetworkInterface
	fillRoutes(&ni, net.Interface{Index: 2, Name: "enp1s0"})
	if ni.Gateway != "192.168.1.1" || !reflect.DeepEqual(ni.DNS, []string{"192.168.1.1", "9.9.9.9"}) {
		t.Fatalf("got %q %v", ni.Gateway, ni.DNS)
	}
	ni = NetworkInterface{}
	fillRoutes(&ni, net.Interface{Index: 3, Name: "enp3s0"})
	if ni.Gateway != "" || ni.DNS != nil {
		t.Fatalf("no route, no state: %q %v", ni.Gateway, ni.DNS)
	}
}
