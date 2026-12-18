// Package version tells which build of the program this is
package version

import (
	"fmt"
	"runtime/debug"
	"time"
)

// These are set by the linker (see scripts/build.sh). A program that was built without the script, for example
// with go install, takes them from the build information of Go.
const unset = "unset"

// Version is the release tag (like v1.0.0), or what git describe says between two releases
var Version string = unset

var Branch string = unset

var Commit string = unset

var Built string = unset

func BuiltTime() *time.Time {
	res, err := time.Parse(time.RFC3339, Built)
	if err != nil {
		return nil
	}
	return &res
}

// fromBuildInfo fills what the linker did not set from the build information of Go
func fromBuildInfo() {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	if Version == unset && info.Main.Version != "" {
		Version = info.Main.Version
	}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			if Commit == unset {
				Commit = setting.Value
			}
		case "vcs.time":
			if Built == unset {
				Built = setting.Value
			}
		}
	}
}

// LocalVersion returns one line: the name of the program, its version, and the details that are known, like
//
//	wait2calm v1.0.0 (commit 8a3a28e56978, branch main, built 2026-12-18T13:02:39)
func LocalVersion() string {
	fromBuildInfo()
	version := Version
	if version == unset {
		version = "(unknown version)"
	}
	var details string
	add := func(name string, value string) {
		if value == unset || value == "" {
			return
		}
		if details != "" {
			details += ", "
		}
		details += name + " " + value
	}
	commit := Commit
	if len(commit) > 12 {
		commit = commit[:12]
	}
	add("commit", commit)
	add("branch", Branch)
	add("built", Built)
	if details == "" {
		return "wait2calm " + version
	}
	return "wait2calm " + version + " (" + details + ")"
}

func PrintVersion() {
	fmt.Println(LocalVersion())
}
