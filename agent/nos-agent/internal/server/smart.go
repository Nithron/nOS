package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"os/exec"
	"strings"
)

type smartSummary struct {
	Passed       *bool `json:"passed,omitempty"`
	TemperatureC *int  `json:"temperature_c,omitempty"`
	PowerOnHours *int  `json:"power_on_hours,omitempty"`
	Reallocated  *int  `json:"reallocated,omitempty"`
	MediaErrors  *int  `json:"media_errors,omitempty"`
	// LastSelfTest is the newest self-test's result: "passed", "failed" or
	// "aborted"; empty when the drive has none logged (F-2).
	LastSelfTest string `json:"last_self_test,omitempty"`
}

func handleSmartSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	dev := r.URL.Query().Get("device")
	if !validDevicePath(dev) {
		writeErr(w, http.StatusBadRequest, "invalid device")
		return
	}
	sum, err := smartForDevice(dev)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

// validDevicePath: a clean path below /dev (it allowed /dev/../etc/x).
func validDevicePath(p string) bool { return validDevice(p) }

func smartForDevice(dev string) (smartSummary, error) {
	// Health, attributes and the self-test log; ATA first, then NVMe.
	out, err := smartctlJSON("-H", "-A", "-l", "selftest", "-j", dev)
	if err != nil {
		out, err = smartctlJSON("-H", "-A", "-l", "selftest", "-j", "-d", "nvme", dev)
	}
	if err != nil {
		return smartSummary{}, err
	}
	return parseSmartctlJSON(out), nil
}

// smartctlJSON runs smartctl (with -j) and returns its JSON. Its exit
// status is a bit mask: bits 0 and 1 mean it couldn't run or open the
// device; the others report the disk's own state (failing, below
// threshold, errors logged), with the output complete. Those were taken
// as failures, so the disks the answer mattered most for showed no SMART
// data at all (pre-v1 found 140).
var smartctlJSON = func(args ...string) ([]byte, error) {
	out, err := runOutput(slowTimeout, "smartctl", args...)
	if smartctlRan(err, 0x3) && json.Valid(out) {
		return out, nil
	}
	return out, err
}

// smartctlRan: smartctl did its job, whatever it found on the disk: it
// exited 0, or with none of the bits in mask set (0x3: it ran and opened
// the device; 0x7: and every command to the disk succeeded).
func smartctlRan(err error, mask int) bool {
	if err == nil {
		return true
	}
	var ee *exec.ExitError
	return errors.As(err, &ee) && ee.ExitCode() > 0 && ee.ExitCode()&mask == 0
}

func parseSmartctlJSON(b []byte) smartSummary {
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	var res smartSummary
	if st, ok := m["smart_status"].(map[string]any); ok {
		if p, ok := st["passed"].(bool); ok {
			res.Passed = &p
		}
	}
	if t, ok := m["temperature"].(map[string]any); ok {
		if c, ok := t["current"].(float64); ok {
			v := int(c)
			res.TemperatureC = &v
		}
	}
	if p, ok := m["power_on_time"].(map[string]any); ok {
		if h, ok := p["hours"].(float64); ok {
			v := int(h)
			res.PowerOnHours = &v
		}
	}
	// ATA attributes: find Reallocated_Sector_Ct (id 5)
	if ata, ok := m["ata_smart_attributes"].(map[string]any); ok {
		if tbl, ok := ata["table"].([]any); ok {
			for _, it := range tbl {
				if row, ok := it.(map[string]any); ok {
					if name, _ := row["name"].(string); strings.EqualFold(name, "Reallocated_Sector_Ct") {
						if raw, ok := row["raw"].(map[string]any); ok {
							if val, ok := raw["value"].(float64); ok {
								v := int(val)
								res.Reallocated = &v
							}
						}
					}
				}
			}
		}
	}
	res.LastSelfTest = lastSelfTest(m)
	// NVMe
	if nvme, ok := m["nvme_smart_health_information_log"].(map[string]any); ok {
		if me, ok := nvme["media_errors"].(float64); ok {
			v := int(me)
			res.MediaErrors = &v
		}
		// Temperature may also be under this struct depending on drive
		if res.TemperatureC == nil {
			if tc, ok := nvme["temperature"].(float64); ok {
				v := int(tc)
				res.TemperatureC = &v
			}
		}
	}
	return res
}

// lastSelfTest reads the newest entry of the drive's self-test log.
func lastSelfTest(m map[string]any) string {
	first := func(v any) map[string]any {
		tbl, _ := v.([]any)
		if len(tbl) == 0 {
			return nil
		}
		row, _ := tbl[0].(map[string]any)
		return row
	}
	// ATA: status.value is the status byte: the high nibble 0 when
	// completed without error, 1 or 2 when aborted or interrupted, 15 while
	// running, others a failure; the low nibble is the percentage left.
	if log, ok := m["ata_smart_self_test_log"].(map[string]any); ok {
		std, _ := log["standard"].(map[string]any)
		if row := first(std["table"]); row != nil {
			st, _ := row["status"].(map[string]any)
			v, _ := st["value"].(float64)
			switch int(v) >> 4 {
			case 0:
				return "passed"
			case 1, 2:
				return "aborted"
			case 15:
				return ""
			default:
				return "failed"
			}
		}
	}
	// NVMe: self_test_result.value 0 is no error, 1 to 4 aborted, 5 to 7
	// failed, 15 an unused entry.
	if log, ok := m["nvme_self_test_log"].(map[string]any); ok {
		if row := first(log["table"]); row != nil {
			res, _ := row["self_test_result"].(map[string]any)
			v, ok := res["value"].(float64)
			switch {
			case !ok || v == 15:
				return ""
			case v == 0:
				return "passed"
			case v <= 4:
				return "aborted"
			default:
				return "failed"
			}
		}
	}
	return ""
}
