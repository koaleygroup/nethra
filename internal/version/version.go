// Package version holds the build version, overridden with -ldflags.
package version

// Version is the released version string. Builds set it with:
//
//	-X github.com/koaleygroup/nethra/internal/version.Version=<version>
var Version = "0.1.0"