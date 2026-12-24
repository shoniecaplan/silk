#!/usr/bin/env bash
# One-time setup on the maintainer's machine. Never run in CI.
set -euo pipefail
repo=shoniecaplan/silk
env=github-pages
export GNUPGHOME="$HOME/.gnupg-silk-apt"
command -v gpg >/dev/null
command -v gh >/dev/null
gh api "repos/$repo/environments/$env" --silent
names=$(gh secret list --repo "$repo" --env "$env" --json name --jq '.[].name')
if grep -qx APT_SIGNING_KEY <<< "$names"; then
  echo "APT_SIGNING_KEY already exists. Refusing to replace it." >&2
  exit 1
fi
if [[ ! -e $GNUPGHOME ]]; then
  mkdir -m 700 "$GNUPGHOME"
  gpg --batch --pinentry-mode loopback --passphrase '' --quick-generate-key \
    'Silk APT archive <shoniecaplan@users.noreply.github.com>' ed25519 sign 0
fi
fingerprint=$(gpg --with-colons --list-secret-keys | awk -F: '$1=="fpr" {print $10}')
[[ $fingerprint =~ ^[0-9A-F]{40}$ ]] || { echo "Expected one dedicated signing key in $GNUPGHOME" >&2; exit 1; }
gh variable set APT_FINGERPRINT --repo "$repo" --env "$env" --body "$fingerprint"
gpg --batch --armor --export-secret-keys "$fingerprint" |
  gh secret set APT_SIGNING_KEY --repo "$repo" --env "$env"
echo "Silk APT fingerprint: $fingerprint"
echo "Keep a secure backup of $GNUPGHOME."
