package metered

import (
	"context"
	"errors"
	"fmt"

	"github.com/godbus/dbus/v5"
)

// check reads NetworkManager's Metered property over the system bus. No
// system bus or no NetworkManager: Unknown.
func check(ctx context.Context) (State, error) {
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return Unknown, nil // no system bus (a container): nothing to ask
	}
	defer conn.Close()
	var v dbus.Variant
	err = conn.Object("org.freedesktop.NetworkManager", "/org/freedesktop/NetworkManager").
		CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, "org.freedesktop.NetworkManager", "Metered").Store(&v)
	if err != nil {
		var de dbus.Error
		if errors.As(err, &de) && (de.Name == "org.freedesktop.DBus.Error.ServiceUnknown" || de.Name == "org.freedesktop.DBus.Error.NameHasNoOwner") {
			return Unknown, nil // NetworkManager isn't running here
		}
		return Unknown, fmt.Errorf("asking NetworkManager: %w", err)
	}
	u, ok := v.Value().(uint32)
	if !ok {
		return Unknown, fmt.Errorf("NetworkManager's Metered is a %T", v.Value())
	}
	return fromNetworkManager(u), nil
}
