//go:build !linux

package network

func readRouteTable() (string, error) {
	return "", nil
}
