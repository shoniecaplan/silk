# Silk for Debian and Ubuntu

Debian 12+ or Ubuntu 22.04+ · APT 2.4+ · amd64 and arm64

Sign in to Tailscale first. APT installs tmux and the OpenSSH client automatically.

## Install

Follow the [APT instructions](../../README.md#apt) to verify the repository file and install Silk. The file includes the public signing key.

Future releases arrive through `apt upgrade`.

## Maintainers

The [APT workflow](../../.github/workflows/apt.yml) publishes the latest stable GitHub release. Pushing a tag alone skips deployment.

<details>
<summary>First publication</summary>

1. Under **Settings → Pages**, choose **GitHub Actions** as the source. Each deployment replaces the entire site.
2. Under **Settings → Environments**, restrict `github-pages` to the `master` branch and `v*` tags. Limit who can create those tags or change the workflow.
3. On a trusted Mac, run these commands from the repository root.

   ```sh
   brew install gnupg gh
   gh auth login
   ./packaging/apt/setup-key.sh
   ```

   The script saves the private key in the `APT_SIGNING_KEY` environment secret and the fingerprint in `APT_FINGERPRINT`. The key has no passphrase or expiry. **Keep an encrypted backup of `~/.gnupg-silk-apt`.** Changing keys requires users to replace `silk.sources`. If the file changes, verify its contents and update the SHA-256 in the main README before publishing.

4. Once the workflow passes on `master`, select **Actions → APT → Run workflow → master**.
5. Check the fingerprint in the run summary against the setup output, then follow the install steps above.

</details>

<details>
<summary>Test locally</summary>

On Ubuntu 24.04 with Go, GnuPG, `apt-utils` and `dpkg`, run from the repository root.

```sh
work=$(mktemp -d)
./packaging/apt/build.sh 0.0.0 "$work/packages"
./packaging/apt/test.sh "$work/packages" 0.0.0
```

The test uses a temporary signing key and leaves system APT sources unchanged.

</details>
