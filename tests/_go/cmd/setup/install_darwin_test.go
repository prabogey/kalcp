package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Only uname and curl are fixtures. Exercise the Mac's own JSON, hashing,
// archive and architecture checks with no Go on the bootstrap's PATH.
func TestReleaseDownload(t *testing.T) {
	fixture := t.TempDir()
	script, err := os.ReadFile("../../scripts/install.sh")
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(fixture, name), data, 0700); err != nil {
			t.Fatal(err)
		}
	}
	const path = "PATH=/usr/bin:/bin"
	if !strings.Contains(string(script), path) {
		t.Fatal("cannot isolate release downloader")
	}
	write("install.sh", []byte(strings.Replace(string(script), path, `PATH="$FIXTURE:/usr/bin:/bin"`, 1)))
	write("uname", []byte("#!/bin/sh\necho \"Darwin $HOST_ARCH\"\n"))
	write("curl", []byte(`#!/bin/sh
set -eu
[ -z "${KALSHI_API_KEY_ID-}" ]
while [ "$1" != -o ]; do url=$1; shift; done
case "$url" in
    https://api.github.com/repos/prabogey/kalcp/*) src=$2 ;;
    https://github.com/prabogey/kalcp/releases/download/*)
        src=${url#*/download/} ;;
    *) exit 1 ;;
esac
cp "$FIXTURE/$src" "$2"
`))

	const archive = "kalcp-darwin-arm64.tar.gz"
	type object = map[string]any
	encode := func(v any) []byte {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	// Ensure a full page of unpublished releases does not hide a valid one.
	var drafts []object
	for range 100 {
		drafts = append(drafts, object{"draft": true, "published_at": nil})
	}
	write("releases-1.json", encode(drafts))

	var tags, releases []object
	add := func(tag, commit, date, arch string) object {
		dir := filepath.Join(fixture, tag)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"setup", "kalcp", "LICENSE", "THIRD_PARTY_NOTICES.md"} {
			// Just the header of an arm64 Mach-O executable. Never launch it.
			header := []byte{0xcf, 0xfa, 0xed, 0xfe, 12, 0, 0, 1, 0, 0, 0, 0, 2, 0, 0, 0}
			if arch == "intel" && name == "kalcp" {
				header[4] = 7
			}
			write(tag+"/"+name, header)
		}
		cmd := exec.Command("/usr/bin/tar", "-czf", archive, "setup", "kalcp", "LICENSE", "THIRD_PARTY_NOTICES.md")
		cmd.Dir = dir
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, archive))
		if err != nil {
			t.Fatal(err)
		}
		hash := fmt.Sprintf("%x", sha256.Sum256(data))
		channel := "stable"
		if strings.HasPrefix(tag, "canary-") || strings.Count(tag, ".") == 1 {
			channel = "canary"
		}
		manifest := encode(object{
			"version": tag, "commit": commit, "channel": channel,
			"os": "darwin", "arch": "arm64", "archive": archive, "sha256": hash,
		})
		write(tag+"/manifest.json", manifest)
		tags = append(tags, object{"name": tag, "commit": object{"sha": commit}})
		release := object{
			"tag_name": tag, "draft": false, "immutable": true, "prerelease": channel == "canary",
			"created_at": date, "published_at": date,
			"assets": []object{
				{"name": "manifest.json", "digest": fmt.Sprintf("sha256:%x", sha256.Sum256(manifest)), "state": "uploaded"},
				{"name": archive, "digest": "sha256:" + hash, "state": "uploaded"},
			},
		}
		releases = append(releases, release)
		return release
	}
	a, b, c := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	add("canary-"+a, a, "2026-01-01", "arm")
	add("v1.0.0", a, "2026-01-02", "arm")
	add("v0.10", b, "2026-01-03", "arm")
	add("canary-"+c, c, "2026-01-04", "arm")["draft"] = true
	add("v2.0.0", c, "2026-01-05", "arm")["assets"] = []object{}
	write("tags-1.json", encode(tags))
	write("releases-2.json", encode(releases))

	home := t.TempDir()
	check := func(request, arch, want, failure string) {
		t.Helper()
		tmp := t.TempDir()
		cmd := exec.Command("/bin/sh", filepath.Join(fixture, "install.sh"), request)
		cmd.Env = []string{"HOME=" + home, "TMPDIR=" + tmp, "FIXTURE=" + fixture, "HOST_ARCH=" + arch, "KALSHI_API_KEY_ID=fixture"}
		var diagnostic strings.Builder
		cmd.Stderr = &diagnostic
		out, err := cmd.Output()
		if entries, err := os.ReadDir(home); err != nil || len(entries) > 0 {
			t.Fatal("download must not change the installation")
		}
		if failure != "" {
			if entries, err := os.ReadDir(tmp); err != nil || len(entries) > 0 {
				t.Fatal("failed download left temporary files")
			}
			if err == nil || len(out) != 0 || !strings.Contains(diagnostic.String(), failure) {
				t.Fatalf("expected %q, got %q (%v)", failure, diagnostic.String(), err)
			}
			return
		}
		if err != nil || !strings.Contains(diagnostic.String(), want) {
			t.Fatalf("%s: %s (%v)", request, diagnostic.String(), err)
		}
		helper := strings.TrimSpace(string(out))
		if info, err := os.Stat(helper); err != nil || filepath.Base(helper) != "setup" || info.Mode()&0100 == 0 {
			t.Fatal("missing executable helper")
		}
	}
	check("canary", "arm64", b, "")
	check("v0.10", "arm64", b, "")
	check("stable", "arm64", a, "")
	check("canary-"+a, "arm64", a, "")
	check(b, "arm64", b, "")
	check(a, "arm64", "", "Ambiguous pin")
	check(c, "arm64", "", "No complete published release")
	check("canary", "x86_64", "", "native Apple silicon")

	if os.Geteuid() != 0 {
		if err := os.Chmod(home, 0500); err != nil {
			t.Fatal(err)
		}
		check("stable", "arm64", "", "Allow writes")
		if err := os.Chmod(home, 0700); err != nil {
			t.Fatal(err)
		}
	}
	add("v3.0.0", c, "2026-02-01", "intel")
	write("tags-1.json", encode(tags))
	write("releases-2.json", encode(releases))
	check("v3.0.0", "arm64", "", "Apple silicon kalcp")
	write("v3.0.0/"+archive, []byte("truncated"))
	check("v3.0.0", "arm64", "", "Checksum mismatch")
	tags[len(tags)-1]["commit"] = object{"sha": a}
	write("tags-1.json", encode(tags))
	check("v3.0.0", "arm64", "", "manifest mismatch for commit")
	if err := os.Remove(filepath.Join(fixture, "tags-1.json")); err != nil {
		t.Fatal(err)
	}
	check("stable", "arm64", "", "Cannot download")
}
