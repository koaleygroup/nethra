//go:build !linux

package discovery

func init() {
	newPlatformSweeper = func() ARPSweeper { return unsupportedSweeper{} }
}
