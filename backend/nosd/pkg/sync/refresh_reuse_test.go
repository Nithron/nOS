package sync

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
)

// A client that crashed after a refresh, before it saved the new tokens,
// can refresh again with the previous refresh token for a short while
// (pre-v1 #78: the old one stopped at once, and the device had to be paired
// again). Outside the window, or once replaced again, it doesn't work.
func TestPreviousRefreshTokenWorksBriefly(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dm := NewDeviceManager(store, zerolog.Nop(), DefaultDeviceManagerConfig())
	clock := time.Now()
	dm.now = func() time.Time { return clock }
	reg, err := dm.RegisterDevice("u-1", DeviceRegisterRequest{DeviceName: "laptop", DeviceType: DeviceTypeLinux})
	if err != nil {
		t.Fatal(err)
	}
	r1 := reg.RefreshToken
	lost, err := dm.RefreshDeviceToken(r1) // the answer never reached the disk
	if err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(time.Minute)
	again, err := dm.RefreshDeviceToken(r1)
	if err != nil {
		t.Fatalf("the previous refresh token a minute later: %v", err)
	}
	if _, err := dm.ValidateDeviceToken(again.DeviceToken, "10.0.0.2", "test"); err != nil {
		t.Fatalf("its device token: %v", err)
	}
	if _, err := dm.RefreshDeviceToken(r1); err == nil {
		t.Fatal("a refresh token two rotations old still works")
	}
	// The tokens that were lost now count as the previous ones, briefly.
	clock = clock.Add(refreshReuseWindow + time.Second)
	if _, err := dm.RefreshDeviceToken(lost.RefreshToken); err == nil {
		t.Fatal("the previous refresh token works after the window")
	}
	if _, err := dm.RefreshDeviceToken(again.RefreshToken); err != nil {
		t.Fatalf("the current refresh token: %v", err)
	}
}
