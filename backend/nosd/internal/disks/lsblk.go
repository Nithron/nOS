package disks

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"time"

	"nos/backend/nosd/pkg/agentclient"
	"nos/backend/nosd/pkg/shell"
)

type lsblkJSON struct {
	Blockdevices []lsblkDevice `json:"blockdevices"`
}

type lsblkDevice struct {
	Name       string        `json:"name"`
	KName      string        `json:"kname"`
	Path       string        `json:"path"`
	Size       any           `json:"size"`
	Rota       *bool         `json:"rota"`
	Type       string        `json:"type"`
	Tran       string        `json:"tran"`
	Vendor     string        `json:"vendor"`
	Model      string        `json:"model"`
	Serial     string        `json:"serial"`
	Mountpoint *string       `json:"mountpoint"`
	FSType     string        `json:"fstype"`
	RM         *bool         `json:"rm"`
	Children   []lsblkDevice `json:"children"`
}

func ParseSizeToBytes(v any) int64 {
	switch t := v.(type) {
	case float64:
		return int64(t)
	case string:
		if n, err := strconv.ParseInt(t, 10, 64); err == nil {
			return n
		}
	}
	return 0
}

// lsblkColumns are the columns Collect reads.
const lsblkColumns = "NAME,KNAME,PATH,SIZE,ROTA,TYPE,TRAN,VENDOR,MODEL,SERIAL,MOUNTPOINT,FSTYPE,RM"

func Collect(ctx context.Context) ([]Disk, error) {
	// -b: sizes in bytes. (-O, every column, can't be combined with -o: on
	// Debian 12 lsblk refused it, so the disk list was always unavailable.)
	args := []string{"-J", "-b", "-o", lsblkColumns}
	res, err := shell.Run(ctx, 5*time.Second, "lsblk", args...)
	if err != nil {
		return nil, err
	}
	var tree lsblkJSON
	if err := json.Unmarshal(res.Stdout, &tree); err != nil {
		return nil, err
	}
	out := []Disk{}
	var walk func(d lsblkDevice)
	walk = func(d lsblkDevice) {
		if d.Type == "disk" || d.Type == "part" {
			out = append(out, Disk{
				Name:       d.Name,
				KName:      d.KName,
				Path:       d.Path,
				SizeBytes:  ParseSizeToBytes(d.Size),
				Rota:       d.Rota,
				Type:       d.Type,
				Tran:       d.Tran,
				Vendor:     d.Vendor,
				Model:      d.Model,
				Serial:     d.Serial,
				Mountpoint: d.Mountpoint,
				FSType:     d.FSType,
				Removable:  d.RM,
			})
		}
		for _, c := range d.Children {
			walk(c)
		}
	}
	for _, d := range tree.Blockdevices {
		walk(d)
	}
	return out, nil
}

// SmartSummaryFor reads a disk's SMART health through nos-agent (smartctl
// needs root; run as the nos user it always failed and every disk showed no
// SMART data). nil when there is none (no SMART support, agent down).
func SmartSummaryFor(ctx context.Context, agentSocket, devicePath string) *SmartSummary {
	var out struct {
		Passed       *bool  `json:"passed"`
		TemperatureC *int   `json:"temperature_c"`
		PowerOnHours *int   `json:"power_on_hours"`
		Reallocated  *int   `json:"reallocated"`
		MediaErrors  *int   `json:"media_errors"`
		LastSelfTest string `json:"last_self_test"`
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := agentclient.New(agentSocket).GetJSON(ctx, "/v1/smart?device="+url.QueryEscape(devicePath), &out); err != nil {
		return nil
	}
	if out.Passed == nil && out.TemperatureC == nil && out.PowerOnHours == nil {
		return nil
	}
	return &SmartSummary{Healthy: out.Passed, TempCelsius: out.TemperatureC, PowerOnHours: out.PowerOnHours,
		Reallocated: out.Reallocated, MediaErrors: out.MediaErrors, LastSelfTest: out.LastSelfTest}
}
