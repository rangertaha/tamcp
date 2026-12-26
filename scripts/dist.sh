#!/bin/sh
# Builds the files of a release in dist/, for Linux and Windows on x86-64.
#
#   scripts/dist.sh 0.1.0
#
# The builds run in containers, so that the Linux binary also works on older
# systems (glibc 2.35), and because DuckDB needs a UCRT toolchain for Windows.
set -eu
cd "$(dirname "$0")/.."
version=${1:?give a version, like 0.1.0}
go=$(sed -n 's/^go //p' go.mod)
module=github.com/rangertaha/tamcp
commit=$(git rev-parse HEAD)
date=$(date -u +%Y-%m-%dT%H:%M:%SZ)
flags="-s -w -X $module/internal.Version=$version -X $module/internal.Commit=$commit -X $module/internal.BuildDate=$date"

[ -z "$(git status --porcelain)" ] || { echo "there are changes that aren't committed" >&2; exit 1; }
rm -rf dist
mkdir -p dist/linux dist/windows
go mod download

# build IMAGE DIR SETUP VARIABLES LDFLAGS OUTPUT
build() {
	docker run --rm -v "$PWD:/src:ro" -v "$(go env GOMODCACHE):/go/pkg/mod:ro" -v "$PWD/dist/$2:/out" -w /src \
		-e GOFLAGS=-buildvcs=false -e GOTOOLCHAIN=local -e CGO_ENABLED=1 "golang:$go-$1" \
		sh -c "$3 && $4 go build -trimpath -ldflags '$flags $5' -o /out/$6 ./cmd/tamcp && chown -R $(id -u):$(id -g) /out" >"dist/$2.log" 2>&1 ||
		{ tail -20 "dist/$2.log" >&2; return 1; }
}
build bookworm linux true "" "" tamcp &
linux=$!
build trixie windows "apt-get -qq update && apt-get -qq install -y g++-mingw-w64-ucrt64" \
	"GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32ucrt-gcc CXX=x86_64-w64-mingw32ucrt-g++" '-extldflags "-static"' tamcp.exe &
windows=$!
wait $linux
wait $windows

# the licenses of what is in the binaries
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/tamcp | sort -u |
	while read -r name v dir; do
		found=$(find "$dir" -maxdepth 1 -type f \( -iname 'licen[sc]e*' -o -iname 'copying*' -o -iname 'notice*' \) | sort)
		[ -n "$found" ] || echo "$name has no license file" >&2
		for f in $found; do
			printf '\n======== %s %s, %s\n\n' "$name" "$v" "$(basename "$f")"
			cat "$f"
		done
	done >dist/THIRD_PARTY_LICENSES

for os in linux windows; do
	name=tamcp-$version-$os-amd64
	mv "dist/$os" "dist/$name"
	cp README.md CHANGELOG.md LICENSE config.hcl dist/THIRD_PARTY_LICENSES "dist/$name"
	cp -r docs examples "dist/$name"
done
cd dist
tar czf "tamcp-$version-linux-amd64.tar.gz" --owner=0 --group=0 "tamcp-$version-linux-amd64"
python3 -m zipfile -c "tamcp-$version-windows-amd64.zip" "tamcp-$version-windows-amd64"
sha256sum ./*.tar.gz ./*.zip | sed 's|\./||' >SHA256SUMS
cat SHA256SUMS
