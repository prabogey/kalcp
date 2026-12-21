package main

import (
	"runtime/debug"
	"testing"
)

// Keep go test ./... useful from a clean checkout. Use the runner directly
// for package selection, coverage and other flags that belong to the inner go test.
func TestPackages(t *testing.T) {
	t.Chdir("..")
	args := []string{"go", "test"}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "-race" && setting.Value == "true" {
				args = append(args, "-race")
			}
		}
	}
	if testing.Verbose() {
		args = append(args, "-v")
	}
	if testing.Short() {
		args = append(args, "-short")
	}
	if err := run(append(args, "./...")); err != nil {
		t.Fatal(err)
	}
}
