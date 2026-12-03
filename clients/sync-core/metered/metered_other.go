//go:build !linux && !windows && !(darwin && cgo)

package metered

import "context"

// check: this system isn't asked.
func check(context.Context) (State, error) { return Unknown, nil }
