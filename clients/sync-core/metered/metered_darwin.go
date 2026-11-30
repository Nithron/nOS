//go:build darwin && cgo

package metered

/*
#cgo LDFLAGS: -framework Network
#include <Network/Network.h>
#include <dispatch/dispatch.h>

// The latest path's state: -1 none seen yet, 0 ordinary, 1 expensive or
// constrained (Low Data Mode). One monitor runs for the process's life and
// updates it; a check reads it.
static int nos_path_state = -1;

static void nos_metered_start(void) {
	nw_path_monitor_t m = nw_path_monitor_create();
	dispatch_queue_t q = dispatch_queue_create("com.nithron.sync.metered", DISPATCH_QUEUE_SERIAL);
	nw_path_monitor_set_queue(m, q);
	nw_path_monitor_set_update_handler(m, ^(nw_path_t path) {
		int costly = nw_path_is_expensive(path);
		if (__builtin_available(macOS 10.15, *)) {
			costly = costly || nw_path_is_constrained(path);
		}
		__atomic_store_n(&nos_path_state, costly ? 1 : 0, __ATOMIC_SEQ_CST);
	});
	nw_path_monitor_start(m);
}

static int nos_metered_state(void) {
	return __atomic_load_n(&nos_path_state, __ATOMIC_SEQ_CST);
}
*/
import "C"

import (
	"context"
	"sync"
	"time"
)

var startMonitor sync.Once

// check reads the network path's state (expensive: a phone's hotspot;
// constrained: Low Data Mode). The first check starts the monitor and waits
// briefly for its first answer.
func check(ctx context.Context) (State, error) {
	startMonitor.Do(func() { C.nos_metered_start() })
	deadline := time.Now().Add(time.Second)
	for {
		switch C.nos_metered_state() {
		case 0:
			return NotMetered, nil
		case 1:
			return Metered, nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return Unknown, nil
		}
		time.Sleep(20 * time.Millisecond)
	}
}
