# Homebrew releases

Silk builds from source. The tap lives in a separate public GitHub repository, `shoniecaplan/homebrew-tap`. Only the formula belongs there.

## First release

1. Confirm that `shoniecaplan/silk` is public and create the public `shoniecaplan/homebrew-tap` repository.
2. Commit the release changes, including the version of the install instructions you want readers to see. Push the commit and a version tag such as `v0.1.0`.
3. Once **Checks** passes, download and unzip its `silk-v0.1.0` artifact. Keep the tarball and formula together. Regenerating the archive can change its checksum.
4. Attach `silk-0.1.0.tar.gz` to a GitHub release for the same tag in `shoniecaplan/silk` and publish it. Use the artifact exactly as downloaded.
5. Copy `Formula/silk.rb` from the artifact to the same path in `shoniecaplan/homebrew-tap`. Review and push it. Check the install below and remove the pending notice from the project README.

For later versions repeat steps 2–5 with a fresh tag. The workflow only prepares files. It has no repository write access.

## Verify the published tap

```sh
brew install shoniecaplan/tap/silk
brew test shoniecaplan/tap/silk
"$(brew --prefix shoniecaplan/tap/silk)/bin/silk" --version
```

Use `type -a silk` to spot any development binary earlier on PATH.

## Local preview

From the repository root, run `./packaging/package.sh 0.1.0`. This creates the source archive and a matching formula in `dist/` without publishing anything. The formula expects the archive at the GitHub release URL. CI substitutes a local file URL for the installation test.

## Debian and Ubuntu

See [the signed APT repository](apt/README.md) for setup, publication and testing.
