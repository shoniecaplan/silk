# Silk

Run `./silk` in a terminal on macOS or Linux. Rebuild with Go 1.26 or later using `go build -o silk .`. Run tests with `go test ./...`.

The viewer discovers visible Linux and macOS peers through `tailscale status --json` at startup and every 30 seconds. The local machine (◆) sorts alongside remote machines (● online, ○ offline), counts toward the online total, and samples directly without SSH, even when Tailscale is unavailable. Each online peer receives one persistent, noninteractive SSH connection to its Tailscale IP. No software is installed remotely. Press **q** to close the viewer and its connections.

Automatic connections use noninteractive SSH. On a failed row press **Enter** to sign in through OpenSSH. The viewer reuses the authenticated connection through a private control socket until exit or 30 seconds of inactivity. No passwords are stored by silk. The viewer uses the short MagicDNS name for SSH configuration and host-key checks while connecting to the Tailscale IP. It retains IP-based SSH settings when the IP is already in known_hosts or there is no usable DNS name.

For an unknown key, select the machine and press **Enter**. Verify the fingerprint with the machine owner before accepting it. For permission errors, check the remote username and SSH key. Press **r** to retry failed peers immediately. The viewer also retries automatically every 15 seconds.

## Controls

Use **↑/↓** or **k/j** to select a machine. **Enter** opens SSH on a remote row or your interactive shell on the local row. **h** launches `htop` on the selected machine. Both actions require tmux on the viewer machine.

The bottom bar shows `origin → destination` for remote sessions or the single local hostname for local sessions, alongside **^] return**. Press **Ctrl+]** to close the interactive session and return to the same dashboard. Monitoring continues in the background. Remote tmux sessions normally stay alive after disconnect. Reopening SSH starts a new shell.

Each view runs in a temporary, isolated local tmux server with its prefix disabled. Your outer tmux and remote tmux configurations are unchanged. If the outer terminal already binds Ctrl+], choose a different `return_key` below.

Sort by **c** for CPU, **m** for used RAM in bytes or **n** for name. Press **r** to rediscover peers.

## Optional configuration

Create `~/.config/silk/config.toml` and restart. Use short Tailscale DNS names. Omit user settings to use SSH defaults.

```toml
return_key = "Ctrl+]" # or Ctrl plus a letter, e.g. Ctrl+g
refresh = 3 # sample interval in seconds
exclude = ["laptop"]
user = "shonie"

[hosts.server-01]
user = "ubuntu"
```

## Metrics

CPU usage averages all logical CPUs. The first CPU reading covers 250 ms, falling back to one second if needed. Subsequent readings follow the configured refresh interval. Linux uses /proc/stat deltas with idle and I/O wait counted as idle. macOS reads Mach counters via osascript once at startup and uses iostat for regular updates. RAM shows used/total GiB. Linux subtracts MemAvailable from MemTotal. macOS estimates use from anonymous, wired and compressed physical pages in vm_stat. This can differ from htop. Apple Silicon GPU utilization appears when ioreg exposes the device counter. OS/ARCH shows the operating system and machine architecture from `uname -m`, with `arm64` displayed as `aarch64`. Narrow terminals hide bars first, then OS/ARCH below 64 columns and cores below 52. Minimum terminal size is 40×6. Set NO_COLOR=1 for plain output.
