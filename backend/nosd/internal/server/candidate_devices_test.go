package server

import (
	"testing"

	"nos/backend/nosd/internal/disks"
)

func TestCandidateDevices(t *testing.T) {
	yes, no := true, false
	list := []disks.Disk{
		{Name: "sda", Path: "/dev/sda", Type: "disk", SizeBytes: 500 << 30, Removable: &no},
		{Name: "sda1", Path: "/dev/sda1", Type: "part", SizeBytes: 500 << 30, FSType: "ext4"},
		{Name: "sdb", Type: "disk", SizeBytes: 16 << 30, FSType: "btrfs"},
		{Name: "sdc", Path: "/dev/sdc", Type: "disk", SizeBytes: 64 << 30, Removable: &yes},
		{Name: "sdd", Path: "/dev/sdd", Type: "disk", SizeBytes: 4 << 30},
		{Name: "sde", Path: "/dev/sde", Type: "disk", SizeBytes: 32 << 30, FSType: "crypto_LUKS"},
	}
	got := candidateDevices(list)
	if len(got) != 3 || got[0].Name != "sda" || got[1].Name != "sdb" || got[2].Name != "sde" {
		t.Fatalf("candidates = %+v", got)
	}
	if got[1].Path != "/dev/sdb" || !got[1].BtrfsMember || len(got[1].Warnings) != 1 {
		t.Errorf("sdb = %+v", got[1])
	}
	if !got[2].LUKS || got[0].BtrfsMember || len(got[0].Warnings) != 0 {
		t.Errorf("sda/sde = %+v %+v", got[0], got[2])
	}
}
