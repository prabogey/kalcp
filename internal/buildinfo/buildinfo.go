// Package buildinfo identifies both programs in a Kalcp release.
package buildinfo

// Set together by scripts/package.py. Source builds retain the development version.
var (
	Version = "0.2.0"
	Commit  = ""
)

func ID() string {
	if Commit == "" || Version == "canary-"+Commit {
		return Version
	}
	return Version + "+" + Commit
}

func Description() string {
	if Commit == "" {
		return ""
	}
	return " Kalcp build " + ID() + "."
}
