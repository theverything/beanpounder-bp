#!/usr/bin/env bash
# Build release archives and checksums: build-release.sh <tag> <output dir>
# Keep the output outside the repo, or Go marks the version as "+dirty".
set -euo pipefail

tag=$1
mkdir -p "$2"
out=$(cd "$2" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  os=${target%/*} arch=${target#*/}
  name=bp_${tag#v}_${os}_${arch}
  bin=bp
  if [ "$os" = windows ]; then bin=bp.exe; fi
  mkdir "$work/$name"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -o "$work/$name/$bin" ./cmd/bp

  version=$(go version -m "$work/$name/$bin" | awk '$1 == "mod" { print $3 }')
  if [ "$version" != "$tag" ]; then
    echo "$name reports version $version, want $tag" >&2
    exit 1
  fi

  cp LICENSE README.md "$work/$name/"
  if [ "$os" = windows ]; then
    (cd "$work" && zip -qr "$out/$name.zip" "$name")
  else
    tar -C "$work" -czf "$out/$name.tar.gz" "$name"
  fi
done

cd "$out"
sha256sum bp_* > checksums.txt
