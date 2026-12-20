#!/bin/sh
# Prepare a verified release. The caller runs the returned helper with --bundle.
set -eu
umask 077
export PATH=/usr/bin:/bin LC_ALL=C
unset KALCP_SETUP_KEY_ID KALSHI_API_KEY_ID KALSHI_PRIVATE_KEY_PATH KALSHI_PRIVATE_KEY_PEM

fail() { echo "$1" >&2; exit 1; }
[ "$(uname -sm)" = 'Darwin arm64' ] || fail "Use a native Apple silicon Mac session."
[ "$#" -eq 1 ] && [ -n "$1" ] || fail "Choose stable, canary, an exact release tag or a full commit."

# Check the nearest existing parent without creating an installation.
case "${HOME:-}" in /*) ;; *) fail "Check the local user's home directory." ;; esac
dest="$HOME/Library/Application Support/kalcp"
while [ ! -e "$dest" ] && [ ! -L "$dest" ]; do dest=$(dirname "$dest"); done
[ -d "$dest" ] && [ ! -L "$dest" ] && [ -w "$dest" ] && [ -x "$dest" ] ||
    fail "Allow writes to Kalcp's Application Support directory on this Mac and retry."

work=$(mktemp -d "${TMPDIR:-/tmp}/kalcp-release.XXXXXXXX")
cd "$work"
work=$(pwd -P)
trap 'rm -rf "$work"' EXIT

fetch() {
    curl -q -fsSL --retry 2 --max-time 90 --proto '=https' --proto-redir '=https' "$1" -o "$2" ||
        fail "Cannot download Kalcp. Check GitHub access, rate limits and temporary storage."
}

# Read public release metadata and the commits behind lightweight or annotated
# tags. A release's target_commitish may just be the default branch.
for kind in releases tags; do
    page=1
    while :; do
        file="$kind-$page.json"
        fetch "https://api.github.com/repos/prabogey/kalcp/$kind?per_page=100&page=$page" "$file"
        plutil -extract 99 raw -expect dictionary "$file" >/dev/null 2>&1 || break
        page=$((page + 1))
    done
done

archive=kalcp-darwin-arm64.tar.gz
# Use the system JavaScript interpreter solely to parse local JSON. Return
# only validated tokens, never a download URL or executable command.
selection=$(osascript -l JavaScript - "$1" "$archive" tags-*.json releases-*.json <<'JS'
ObjC.import('Foundation')
function run([request, archive, ...pages]) {
    const tags = new Map()
    const releases = []
    for (const page of pages) {
        const text = $.NSString.stringWithContentsOfFileEncodingError(page, $.NSUTF8StringEncoding, null)
        const data = JSON.parse(ObjC.unwrap(text))
        if (!Array.isArray(data)) throw Error('Invalid GitHub response')
        if (page.startsWith('tags-')) {
            for (const tag of data) tags.set(tag.name, tag.commit.sha)
        } else {
            releases.push(...data)
        }
    }

    function digest(assets, name) {
        const files = assets.filter(a => a.name === name && a.state === 'uploaded')
        if (files.length === 1 && /^sha256:[0-9a-f]{64}$/.test(files[0].digest)) {
            return files[0].digest.slice(7)
        }
    }
    const matches = []
    for (const r of releases) {
        if (r.draft !== false || !r.immutable || !r.published_at || !r.created_at) continue
        const tag = r.tag_name
        const commit = tags.get(tag)
        if (!/^[0-9a-f]{40}$/.test(commit)) continue
        const channel = tag === 'canary-' + commit || /^v\d+\.\d+$/.test(tag) ? 'canary' : 'stable'
        if (channel === 'stable' && !/^v\d+\.\d+\.\d+$/.test(tag)) continue
        if (r.prerelease !== (channel === 'canary')) continue
        if (![channel, tag, commit].includes(request)) continue
        const manifest = digest(r.assets, 'manifest.json')
        const bundle = digest(r.assets, archive)
        if (!manifest || !bundle) continue
        matches.push({r, fields: [channel, tag, commit, manifest, bundle]})
    }
    if (!matches.length) throw Error('No complete published release matches the request')
    if (matches.length > 1 && !['stable', 'canary'].includes(request)) {
        throw Error('Ambiguous pin. Choose an exact release tag')
    }
    matches.sort((a, b) => Date.parse(b.r.created_at) - Date.parse(a.r.created_at) || b.r.id - a.r.id)
    return matches[0].fields.join(' ')
}
JS
)
read -r channel version commit manifest_hash archive_hash <<EOF
$selection
EOF
echo "Resolved $channel $version at $commit" >&2

base="https://github.com/prabogey/kalcp/releases/download/$version"
verified_download() {
    fetch "$base/$1" "$1"
    actual=$(shasum -a 256 "$1")
    [ "${actual%% *}" = "$2" ] || fail "Checksum mismatch for $1. Discard this download."
}
expect() {
    [ "$(plutil -extract "$1" raw -expect string manifest.json)" = "$2" ] ||
        fail "Release manifest mismatch for $1. Check the requested release."
}
verified_download manifest.json "$manifest_hash"
expect version "$version"
expect channel "$channel"
expect commit "$commit"
expect os darwin
expect arch arm64
expect archive "$archive"
expect sha256 "$archive_hash"
verified_download "$archive" "$archive_hash"

# Check the exact names and require regular files before extraction.
tar -tzf "$archive" >names
[ "$(sort names)" = "$(printf '%s\n' LICENSE THIRD_PARTY_NOTICES.md kalcp setup)" ] ||
    fail "Unexpected archive contents."
tar -tvzf "$archive" >listing
if grep -qv '^-' listing; then fail "Unexpected archive file type."; fi
tar -xzf "$archive"
for program in setup kalcp; do
    [ -x "$program" ] && [ "$(file -b "$program")" = 'Mach-O 64-bit executable arm64' ] ||
        fail "Expected an executable Apple silicon $program."
done
rm -f "$archive" names listing tags-*.json releases-*.json
trap - EXIT
printf '%s\n' "$work/setup"
