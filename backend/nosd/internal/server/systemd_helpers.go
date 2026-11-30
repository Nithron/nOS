package server

import (
	"strconv"
	"strings"
)

// Helpers for reading systemd units (services health).

func getServiceDisplayName(name string) string {
	displayNames := map[string]string{
		"nosd":       "nOS Daemon",
		"nos-agent":  "nOS Agent",
		"caddy":      "Web Server (Caddy)",
		"smbd":       "SMB/CIFS Server",
		"nfs-server": "NFS Server",
		"docker":     "Docker Engine",
	}
	if display, ok := displayNames[name]; ok {
		return display
	}
	return name
}

func parseSystemdShow(output string) map[string]string {
	props := make(map[string]string)
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			props[parts[0]] = parts[1]
		}
	}
	return props
}

func parseInt(s string) (int, error) {
	return strconv.Atoi(strings.TrimSpace(s))
}

func parseIntWithDefault(s string, defaultVal int) int {
	if s == "" {
		return defaultVal
	}
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return defaultVal
	}
	return v
}
