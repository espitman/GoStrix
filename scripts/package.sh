#!/usr/bin/env bash
# Build CLI archives from a reviewed source checkout without publishing anything.
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?usage: scripts/package.sh vX.Y.Z}
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
export GOWORK=off CGO_ENABLED=0 COPYFILE_DISABLE=1
out="$PWD/dist/$version"
if [[ -e "$out" ]]; then echo "Output already exists: $out" >&2; exit 1; fi
mkdir -p dist
stage=$(mktemp -d "$PWD/dist/.package.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
mkdir "$stage/files" "$stage/archives"
cp LICENSE README.md CHANGELOG.md "$stage/files/"
for os in darwin linux; do
  for arch in amd64 arm64; do
    name="gostrix_${version}_${os}_${arch}"
    echo "Building $name"
    GOOS="$os" GOARCH="$arch" go build -mod=readonly -trimpath -buildvcs=false \
      -ldflags "-s -w -X github.com/espitman/GoStrix/cli/commands.Version=$version" \
      -o "$stage/files/gostrix" ./cli/cmd/gostrix
    if [[ "$os/$arch" == "$(go env GOHOSTOS)/$(go env GOHOSTARCH)" ]]; then
      "$stage/files/gostrix" --version | grep -F "CLI $version "
      "$stage/files/gostrix" --help >/dev/null
    fi
    tar -czf "$stage/archives/$name.tar.gz" -C "$stage/files" gostrix LICENSE README.md CHANGELOG.md
  done
done
(
  cd "$stage/archives"
  shasum -a 256 ./*.tar.gz > SHA256SUMS
  shasum -a 256 -c SHA256SUMS
)
mv "$stage/archives" "$out"
