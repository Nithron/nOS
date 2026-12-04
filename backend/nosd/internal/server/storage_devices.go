package server

import (
	"context"
	"net/http"
	"strings"
	"time"

	"nos/backend/nosd/internal/disks"
)

// minCandidateBytes is the smallest disk offered for a new pool.
const minCandidateBytes = 8 << 30

type deviceDTO struct {
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	Size        uint64   `json:"size"`
	Model       string   `json:"model,omitempty"`
	Serial      string   `json:"serial,omitempty"`
	Rota        *bool    `json:"rota,omitempty"`
	FsType      string   `json:"fsType,omitempty"`
	BtrfsMember bool     `json:"btrfsMember"`
	LUKS        bool     `json:"luks"`
	Warnings    []string `json:"warnings"`
}

// candidateDevices are the whole, fixed disks of at least 8 GiB, flagged
// when they already hold a filesystem.
func candidateDevices(list []disks.Disk) []deviceDTO {
	out := []deviceDTO{}
	for _, d := range list {
		if d.Type != "disk" || (d.Removable != nil && *d.Removable) || d.SizeBytes < minCandidateBytes {
			continue
		}
		path := d.Path
		if path == "" {
			path = "/dev/" + d.Name
		}
		dto := deviceDTO{
			Name: d.Name, Path: path, Size: uint64(d.SizeBytes), Model: d.Model, Serial: d.Serial, Rota: d.Rota,
			FsType: d.FSType, BtrfsMember: d.FSType == "btrfs", LUKS: strings.EqualFold(d.FSType, "crypto_LUKS"),
			Warnings: []string{},
		}
		if d.FSType != "" {
			dto.Warnings = append(dto.Warnings, "existing-filesystem")
		}
		out = append(out, dto)
	}
	return out
}

// handleListDevices lists the disks a pool can be made of. (It read lsblk
// through its own parser, asking for -O with -o, which lsblk refuses, and
// checked btrfs membership with a command that needs root.)
func handleListDevices(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	list, err := disks.Collect(ctx)
	if err != nil {
		writeJSON(w, deviceList{Devices: []deviceDTO{}, Error: err.Error()})
		return
	}
	writeJSON(w, deviceList{Devices: candidateDevices(list)})
}

// deviceList is GET /api/v1/devices: the candidate disks, and why the list
// is empty when the disks couldn't be read.
type deviceList struct {
	Devices []deviceDTO `json:"devices"`
	Error   string      `json:"error,omitempty"`
}
