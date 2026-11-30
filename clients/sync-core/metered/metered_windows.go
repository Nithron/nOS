package metered

import (
	"context"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// GetNetworkConnectivityHint is in Windows 10 2004 and later.
var procConnectivityHint = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetNetworkConnectivityHint")

// connectivityHint is NL_NETWORK_CONNECTIVITY_HINT.
type connectivityHint struct {
	Level                int32
	Cost                 int32
	ApproachingDataLimit uint8
	OverDataLimit        uint8
	Roaming              uint8
}

// check reads Windows' connectivity hint; an older Windows: Unknown.
func check(context.Context) (State, error) {
	if err := procConnectivityHint.Find(); err != nil {
		return Unknown, nil
	}
	var h connectivityHint
	if r, _, _ := procConnectivityHint.Call(uintptr(unsafe.Pointer(&h))); r != 0 {
		return Unknown, fmt.Errorf("GetNetworkConnectivityHint: status %#x", r)
	}
	return fromConnectivityHint(h.Cost, h.OverDataLimit != 0, h.Roaming != 0), nil
}
