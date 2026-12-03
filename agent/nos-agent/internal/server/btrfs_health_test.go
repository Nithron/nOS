package server

import "testing"

func TestBtrfsHealthParsing(t *testing.T) {
	stats := "[/dev/sdb].write_io_errs    0\n[/dev/sdb].read_io_errs     3\n[/dev/sdb].corruption_errs  2\n[/dev/sdc].write_io_errs    0\n[devid:2].read_io_errs 0\n"
	got := parseDeviceStats(stats)
	if len(got) != 1 || got["/dev/sdb"] != 5 {
		t.Fatalf("%v", got)
	}
	if !showsMissing("Label: 'tank'  uuid: x\n\tTotal devices 2 FS bytes used 1.00GiB\n\tdevid    1 size 10.00GiB used 2.00GiB path /dev/sdb\n\t*** Some devices missing\n") {
		t.Fatal("missing not seen")
	}
	if showsMissing("Label: 'tank'\n\tdevid    1 size 10.00GiB used 2.00GiB path /dev/sdb\n") {
		t.Fatal("a whole pool seen as missing a device")
	}
}
