package server

import "testing"

func TestParseQgroupShow(t *testing.T) {
	limited := `Qgroupid    Referenced    Exclusive   Max referenced   Max exclusive   Path
--------    ----------    ---------   --------------   -------------   ----
0/257         52428800     52428800         67108864            none   shares/Family
`
	u, ok := parseQgroupShow(limited)
	if !ok || !u.Quota || u.Used != 52428800 || u.Limit != 67108864 {
		t.Fatalf("limited: %+v %v", u, ok)
	}
	open := "qgroupid rfer excl max_rfer max_excl\n-------- ---- ---- -------- --------\n0/258 16384 16384 none none\n"
	if u, ok := parseQgroupShow(open); !ok || u.Used != 16384 || u.Limit != 0 {
		t.Fatalf("no limit: %+v %v", u, ok)
	}
	if _, ok := parseQgroupShow("ERROR: can't list qgroups: quotas not enabled\n"); ok {
		t.Fatal("an error parsed as usage")
	}
}
