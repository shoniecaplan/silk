#!/usr/bin/env bash
# Produce a matched source archive and tap formula. Nothing is published here.
set -eu
cd "$(dirname "$0")/.."
version=${1:-}
if [[ ! $version =~ ^[0-9]+[.][0-9]+[.][0-9]+$ ]]; then
  echo "Usage: packaging/package.sh 0.1.0" >&2
  exit 1
fi

name="silk-$version"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/$name/internal/app"
cp LICENSE README.md go.mod go.sum main.go "$work/$name/"
cp internal/app/*.go "$work/$name/internal/app/"
mkdir -p dist/Formula
archive="dist/$name.tar.gz"
COPYFILE_DISABLE=1 tar -C "$work" -czf "$archive" "$name"
checksum=$(shasum -a 256 "$archive")
sed -e "s/@VERSION@/$version/g" -e "s/@SHA256@/${checksum%% *}/g" \
  packaging/silk.rb.in > dist/Formula/silk.rb
printf '%s\n' "$checksum" 'dist/Formula/silk.rb'
