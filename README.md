# Silk

A terminal dashboard and SSH launcher for your Tailscale network.

```text
silk  2/3 online
    HOST ↑               CORES  CPU    RAM (GiB)     GPU
  ◆ macmini                 12    4%     5.6/24.0     1%
› ● server                  24   12%     8.7/61.3
  ○ laptop                      offline
```

Pick a machine and press **Enter** to open a shell. The bottom bar shows where you are. Press **Ctrl+]** to disconnect and return to the dashboard.

## Quick start

On macOS or Linux, you'll need Go 1.26+, the Tailscale CLI, OpenSSH, and tmux. From the project directory, run

```sh
go build -o silk .
./silk
```

Silk uses SSH to read remote metrics. If a machine needs a login, select it and press **Enter**. No remote Silk installation is required.

## Keys

| Key | Action |
| --- | --- |
| `↑` `↓` or `k` `j` | Select a machine |
| `Enter` | Open SSH or a local shell |
| `h` | Open htop where installed |
| `Ctrl+]` | Return to Silk |
| `c` `m` `n` | Sort by CPU, RAM, or name |
| `r` | Refresh the machine list |
| `q` | Quit Silk |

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

Use the short names shown in the dashboard. Set `user` above the host sections to choose a default SSH username.

</details>
