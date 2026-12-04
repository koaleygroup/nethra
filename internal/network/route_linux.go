//go:build linux

package network

import "os"

func readRouteTable() (string, error) {
	raw, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
