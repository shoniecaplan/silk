# Silk

Minimal SSH launcher for your Tailscale network.

<img width="2652" height="1204" alt="silk-first" src="https://github.com/user-attachments/assets/96df8e89-6bb4-4587-b4cb-41f041ffb0f9" />

> Pick a machine and press `Enter` to open a shell. The bottom bar shows where you are.

<img width="2652" height="1204" alt="silk-second" src="https://github.com/user-attachments/assets/5f213e34-d91d-4139-8268-9dc14d6faca5" />

> Press `Ctrl+]` to disconnect and return to the dashboard.

## Install

Silk runs on macOS and Linux. Only the viewer machine needs Silk.

**Homebrew** · Includes tmux as a dependency.

```sh
brew install shoniecaplan/tap/silk
silk
```

**APT** · Debian 12+ or Ubuntu 22.04+ on x86-64 or AArch64. APT installs tmux and OpenSSH automatically.

Download the repository file, which includes Silk’s public signing key.

```sh
curl -fsSLo silk.sources https://shoniecaplan.github.io/silk/silk.sources
sha256sum silk.sources
```

Continue only if the checksum matches `site/silk.sources` in the [latest successful APT deployment](https://github.com/shoniecaplan/silk/actions/workflows/apt.yml) summary.

```sh
sudo install -m 0644 silk.sources /etc/apt/sources.list.d/silk.sources
sudo apt update
sudo apt install silk
silk
```

**From source** · With Go 1.26+ and tmux, run these commands in the project directory.

```sh
go build -trimpath -o silk .
./silk
```

Silk uses Tailscale SSH or your existing SSH keys. It never stores passwords.

Sign in to Tailscale and make sure `tailscale` and `ssh` are on your `PATH`.

If a machine requires login, select it and press `Enter` to sign in or `?` for help setting up automatic login.

## Keys

| Key | Action |
| --- | --- |
| `↑` `↓` or `k` `j` | Select a machine |
| `Enter` | Open SSH or a local shell |
| `h` | Open htop where installed |
| `Ctrl+]` | Return to Silk |
| `c` `m` `n` | Sort by CPU, RAM, or name |
| `r` | Refresh the machine list |
| `?` | Show shortcuts and automatic login help for the selected machine |
| `q` | Quit Silk |

<details>
<summary>Automatic login</summary>

Select a remote machine and press **?** for its `ssh-copy-id` command. **Esc** returns to the dashboard. Silk never saves passwords.

**OpenSSH** — Use an existing key or run `ssh-keygen -t ed25519` locally to create one. Keep existing keys intact. If the key has a passphrase, load it into your SSH agent with `ssh-add`.

Run the suggested [ssh-copy-id](https://manpages.debian.org/trixie/openssh-client/ssh-copy-id.1.en.html) command on your own machine to install your public key. Verify the host fingerprint before accepting it. This example uses the account `alex` on `server`.

```sh
ssh-copy-id alex@server
ssh -o BatchMode=yes -o ControlPath=none alex@server true
```

The second command checks a fresh login. If it succeeds, press **r** in Silk.

**[Tailscale SSH](https://tailscale.com/docs/features/tailscale-ssh)** — Enable it on the destination and allow the account in your tailnet policy. You can skip copying keys. Your policy may require periodic sign-in.

</details>

<details>
<summary>Optional settings</summary>

Save any of these settings in `~/.config/silk/config.toml` and restart Silk.

```toml
refresh = 3
return_key = "Ctrl+]"
exclude = ["laptop"]

[hosts.server]
user = "ubuntu"
```

Silk matches `~/.ssh/config` using the short Tailscale name when available and connects to the Tailscale IP. Omit `user` to keep your SSH username. A per-host `user` overrides the global Silk setting.

</details>

[MIT license](LICENSE)
