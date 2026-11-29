//go:build windows

package server

func mustBeRoot() error { return nil }

func isSubvolume(string) (bool, error) { return false, nil }
