#!/usr/bin/env bash
# Run from the source tree. The output directory must be new.
set -euo pipefail
version=${1:?expected version}
out=${2:?expected output directory}
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 1
mkdir "$out"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

for arch in amd64 arm64; do
  root="$work/$arch"
  mkdir -p "$root/DEBIAN" "$root/usr/bin" "$root/usr/share/doc/silk"
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -mod=readonly -trimpath -buildvcs=false \
    -ldflags="-s -w -X main.version=$version" -o "$root/usr/bin/silk" .
  install -m 644 LICENSE "$root/usr/share/doc/silk/copyright"
  cat > "$root/DEBIAN/control" <<CONTROL
Package: silk
Version: $version-1
Architecture: $arch
Maintainer: Shonie Caplan <shoniecaplan@users.noreply.github.com>
Section: net
Priority: optional
Depends: openssh-client, tmux
Homepage: https://github.com/shoniecaplan/silk
Description: Terminal dashboard and SSH launcher for Tailscale
 View machine metrics and open SSH sessions on your tailnet.
 Requires a configured Tailscale client on the viewer machine.
CONTROL
  dpkg-deb --root-owner-group -Zxz --build "$root" "$out/silk_${version}-1_$arch.deb"
done
