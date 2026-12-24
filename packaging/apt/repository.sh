#!/usr/bin/env bash
# Sign with a key already present in the caller's GnuPG keyring.
set -euo pipefail
packages=$(realpath "${1:?expected package directory}")
site=${2:?expected new site directory}
fingerprint=${3:?expected signing key fingerprint}
[[ $fingerprint =~ ^[0-9A-F]{40}$ ]] || exit 1
mkdir "$site"
cd "$site"
gpg --batch --export "$fingerprint" > silk.gpg
test -s silk.gpg
# APT 2.4+ accepts a repository-specific public key inside a deb822 source.
cat > silk.sources <<'SOURCE'
Types: deb
URIs: https://shoniecaplan.github.io/silk/
Suites: stable
Components: main
Architectures: amd64 arm64
Signed-By:
SOURCE
gpg --batch --armor --export "$fingerprint" | sed -e 's/^$/./' -e 's/^/ /' >> silk.sources

for arch in amd64 arm64; do
  deb=("$packages"/silk_*_"$arch".deb)
  [[ ${#deb[@]} == 1 && -f ${deb[0]} ]]
  [[ $(dpkg-deb -f "${deb[0]}" Package) == silk ]]
  [[ $(dpkg-deb -f "${deb[0]}" Architecture) == "$arch" ]]
  version=$(dpkg-deb -f "${deb[0]}" Version)
  [[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+-1$ && $version == "${first_version:-$version}" ]]
  first_version=$version
  pool="pool/main/$arch"
  index="dists/stable/main/binary-$arch"
  mkdir -p "$pool" "$index"
  cp "${deb[0]}" "$pool/silk_${version}_$arch.deb"
  apt-ftparchive packages "$pool" > "$index/Packages"
  test -s "$index/Packages"
  gzip -n -9 -c "$index/Packages" > "$index/Packages.gz"
done

apt-ftparchive -o APT::FTPArchive::Release::Origin=Silk \
  -o APT::FTPArchive::Release::Label=Silk \
  -o APT::FTPArchive::Release::Suite=stable \
  -o APT::FTPArchive::Release::Codename=stable \
  -o 'APT::FTPArchive::Release::Architectures=amd64 arm64' \
  -o APT::FTPArchive::Release::Components=main release dists/stable > Release
mv Release dists/stable/
cd dists/stable
gpg --batch --pinentry-mode error --local-user "$fingerprint" --digest-algo SHA256 \
  --output InRelease --clearsign Release
gpgv --keyring "$PWD/../../silk.gpg" InRelease
