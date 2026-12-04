// Package version is used by the release process to add an
// informative version string to some commands.
package version

import (
	"fmt"
	"runtime"
	"time"
)

//go:generate go run make_version.go

// These strings will be overwritten by an init function in
// created by make_version.go during the release process.
var (
	BuildTime = time.Time{}
	GitSHA    = ""
	Semver    = ""
)

// Version returns a newline-terminated string describing the current
// version of the build.
func Version() string {
	if GitSHA == "" {
		return "devel\n"
	}

	str := fmt.Sprintf(`    Version:        %s
    Build time:     %s
    Git hash:       %s
    Go version:     %s
`, Short(),
		BuildTime.In(time.UTC).Format(time.Stamp+" 2006 UTC"),
		GitSHA,
		runtime.Version(),
	)
	return str
}

// Short returns the release version if one was stamped, the git hash
// otherwise, and "devel" for unstamped builds.
func Short() string {
	switch {
	case Semver != "":
		return Semver
	case GitSHA != "":
		return GitSHA
	default:
		return "devel"
	}
}
