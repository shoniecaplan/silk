#!/usr/bin/env bash
# Test with an ephemeral key and isolated APT lists. No system sources are modified.
set -euo pipefail
packages=$(realpath "$1")
version=$2
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export GNUPGHOME="$work/gnupg"
mkdir -m 700 "$GNUPGHOME"
gpg --batch --pinentry-mode loopback --passphrase '' --quick-generate-key "Silk CI" ed25519 sign 1d
fingerprint=$(gpg --with-colons --list-secret-keys | awk -F: '$1=="fpr" {print $10;exit}')
"$(dirname "$0")/repository.sh" "$packages" "$work/site" "$fingerprint"

cd "$work"
mkdir -p lists/partial
sed "s|^URIs: https://shoniecaplan.github.io/silk/$|URIs: file:$PWD/site/|" site/silk.sources > silk.sources
opts=(-o "Dir::Etc::sourcelist=$PWD/silk.sources" -o Dir::Etc::sourceparts=-
      -o "Dir::State::lists=$PWD/lists" -o Dir::Cache::pkgcache= -o Dir::Cache::srcpkgcache=
      -o APT::Architectures::=amd64 -o APT::Architectures::=arm64)
apt-get "${opts[@]}" --error-on=any update
for arch in amd64 arm64; do
  apt-cache "${opts[@]}" show "silk:$arch=$version-1" > record
  grep -Fx 'Depends: openssh-client, tmux' record
  grep -Fx "SHA256: $(sha256sum "$packages/silk_${version}-1_$arch.deb" | cut -d' ' -f1)" record
done
dpkg-deb -x "$packages/silk_${version}-1_$(dpkg --print-architecture).deb" root
test "$(root/usr/bin/silk --version)" = "silk $version"

# A changed Release must fail even if the public key is still trusted.
sed -i 's/^Origin: Silk$/Origin: Modified/' site/dists/stable/InRelease
rm -rf lists
mkdir -p lists/partial
if apt-get "${opts[@]}" --error-on=any update > rejected.log 2>&1; then
  echo "APT accepted modified repository metadata" >&2
  exit 1
fi
grep -Ei 'BADSIG|bad signature|invalid signature|signatures were invalid' rejected.log
