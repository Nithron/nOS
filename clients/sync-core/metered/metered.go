// Package metered says whether this computer's connection is metered (a
// phone's hotspot, a capped plan), so the sync can wait for another one
// when the user asks it to (pre-v1 #80, F-14).
package metered

import "context"

// State is what the system says about the connection.
type State int

const (
	// Unknown: the system doesn't say (no NetworkManager, an older
	// Windows, a check that failed). The sync treats it as not metered.
	Unknown State = iota
	// NotMetered: an ordinary connection.
	NotMetered
	// Metered: a connection the system marks as costing by use.
	Metered
)

func (s State) String() string {
	switch s {
	case NotMetered:
		return "not metered"
	case Metered:
		return "metered"
	default:
		return "unknown"
	}
}

// Check asks the system whether the connection is metered: NetworkManager
// on Linux, the connectivity hint on Windows, the network path on macOS.
func Check(ctx context.Context) (State, error) {
	return check(ctx)
}

// fromNetworkManager maps NetworkManager's NMMetered (0 unknown, 1 yes,
// 2 no, 3 guess-yes, 4 guess-no).
func fromNetworkManager(v uint32) State {
	switch v {
	case 1, 3:
		return Metered
	case 2, 4:
		return NotMetered
	default:
		return Unknown
	}
}

// fromConnectivityHint maps Windows' NL_NETWORK_CONNECTIVITY_HINT: its cost
// (0 unknown, 1 unrestricted, 2 fixed, 3 variable), over the data limit,
// roaming.
func fromConnectivityHint(cost int32, overDataLimit, roaming bool) State {
	switch {
	case overDataLimit || roaming || cost == 2 || cost == 3:
		return Metered
	case cost == 1:
		return NotMetered
	default:
		return Unknown
	}
}
