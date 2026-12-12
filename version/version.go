// Package version gives the version of the running build.
package version

import "runtime/debug"

// Version overrides the version from the Go build info. Set it at link
// time with -ldflags "-X github.com/wlritchi/netboot/version.Version=v1.2.3"
// for builds that have no VCS information, such as the Docker build.
var Version = ""

// String returns the version of the running build: Version if it is
// set, else the main module version that the Go toolchain recorded
// (a tag or pseudo-version for builds from a git checkout or from
// "go install ...@version"), else "(devel)".
func String() string {
	if Version != "" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}
