# svcctl

`svcctl` manages macOS `launchd` services from the terminal. Select a LaunchAgent or LaunchDaemon to inspect its PID, CPU usage, memory and recent logs. From the same row you can restart the service, check its listening ports or open its configuration file.

[简体中文](README.md) · [Download for Apple Silicon](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/svcctl-v0.2.0-darwin-arm64) · [v0.2.0 release](https://github.com/zihaveaDream/svcctl/releases/tag/v0.2.0)

![The Hysteria service selected in CONTROL mode, with PID, port 1080 and recent logs in the detail pane](docs/images/overview-en.png)

The three screenshots use the v0.2.0 interface with sample services, logs and diagnostic results.

## Install

On an **Apple Silicon Mac**, save the executable linked above and the [SHA256 checksum file](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/SHA256SUMS.txt) in the same directory. From that directory, verify the download, install it in your user bin directory and start it:

```sh
shasum -a 256 -c SHA256SUMS.txt &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 755 svcctl-v0.2.0-darwin-arm64 "$HOME/.local/bin/svcctl" &&
  "$HOME/.local/bin/svcctl"
```

To build on an **Intel or Apple Silicon Mac**, use Git and Go 1.24.2 or later:

```sh
git clone https://github.com/zihaveaDream/svcctl.git
cd svcctl
CGO_ENABLED=0 go build -mod=readonly -o svcctl .
./svcctl
```

On first launch, `svcctl` scans `~/Library/LaunchAgents`, `/Library/LaunchAgents` and `/Library/LaunchDaemons`. The interface defaults to Chinese. To switch to English, add `language = "en"` at the top of the [configuration file](#configuration).

## Manage services

The service list opens in NORMAL mode. Use `j` and `k` or the arrow keys to move the selection. A green `●` marks a running service, a red `✗` marks a crash and a yellow `⚠` marks a configured service whose plist is missing. For a gray `○`, check the State field in the detail pane.

Press `c` to enter CONTROL mode. Keys are case-sensitive.

| Action on the selected service | Key |
| --- | --- |
| Enable and start, stop or restart | `S`, `s`, `r` |
| Enable, disable or disable and stop | `a`, `d`, `D` |
| Restore saved state | `R` |
| List listening TCP ports or test a proxy | `p`, `t` |
| Follow logs | `l` |
| Edit the service config or the svcctl config | `e`, `E` |

Use `D` to take a running service offline and keep it disabled. Lowercase `d` changes only its enabled setting. Before `S`, `s`, `a`, `d` or `D`, svcctl saves the service's running state, enabled setting and plist path in `~/.config/svcctl/restore.json`. A failed save cancels the operation. `R` restores that state and removes the record on success. `r` restarts the service without writing a restore point. Changes to system daemons require macOS administrator authorization.

For a long list, press `f` for JUMP mode. Type a capital letter to jump to the first match and repeat it to cycle through the rest. Press `n` to sort by name or `p` to sort by PID. A second press reverses the sort and keeps the same service selected. `Enter` switches to CONTROL. On the main screen, `Esc` returns to NORMAL, `?` opens the key reference and `q` quits from NORMAL.

## Logs and diagnostics

**Logs.** In CONTROL, `l` follows the file named in the service's `StandardErrorPath`. Press `f` to switch between stderr and stdout, and `q` to return. If the first log view reports `no log path`, check the stderr entry in the plist. To edit the service's own configuration, press `e`. After a saved change, svcctl offers to restart the service.

**Proxy.** Press `t` in CONTROL to test a SOCKS5 or HTTP proxy. svcctl finds the selected process's listening ports with `lsof`. If it finds none, it tries the service's configured `ports`, then its `proxy` URL if the port list is empty. The test requests `https://api.ip.sb/ip` for the exit IP and `https://www.google.com` for HTTPS connectivity. The result shows each request's HTTP status or error and elapsed time. Press `r` or `t` to retry, or `Esc` to cancel and return.

![Proxy test for the sample SOCKS5 listener on port 1080, showing its exit IP and the two HTTP responses](docs/images/proxy-en.png)

**Sleep.** Press `P` in NORMAL or CONTROL to see which processes hold sleep assertions. Each finding includes the corresponding `pmset` line. Scheduled wake events and power settings follow below. Press `r` to refresh, or run `svcctl --power` to print the report from a shell.

![A sleep assertion held by the sample DemoSync process, followed by the original pmset output](docs/images/power-en.png)

## Changes in v0.2.0

- The proxy results screen tests the service's live ports, displays the exit IP and supports retries. A successful test cancels pending fallback probes.
- Start, stop and restart now show a pending action, ignore repeat requests while it runs and refresh the service's status when it finishes. Port checks distinguish an empty listener list from a failed lookup.
- The interface supports English and Chinese. Change `language` through CONTROL → `E` to apply the setting when you leave the editor.

## Configuration

`svcctl --init` creates `~/.config/svcctl/config.toml` from the current user's LaunchAgents and refuses to overwrite an existing file. For a minimal English configuration, `language = "en"` is sufficient. Place it before the first `[[service]]` entry.

```toml
language = "en"

[[service]]
label = "org.example.hysteria"
display = "Hysteria"
description = "Local SOCKS5 proxy"
ports = [1080]
proxy = "socks5h://127.0.0.1:1080"
config_path = "/Users/demo/.config/hysteria/client.yaml"
```

Use the `Label` from the service's plist and an absolute path for `config_path`. `display` overrides the name derived from the label. `description` overrides the detected description. If `config_path` is omitted, svcctl looks for a config argument such as `-c` or `--config` in the plist. In CONTROL, `E` opens svcctl's own config in `$EDITOR` and applies changes on return. Restart svcctl after editing the file outside the program.

| Top-level setting | Default | Purpose |
| --- | --- | --- |
| `language` | `"zh"` | Interface language, `"zh"` or `"en"` |
| `refresh_interval` | `"2s"` | Time between status polls |
| `log_preview_lines` | `5` | Log lines shown in the detail pane |
| `show_unregistered` | `true` | Include services discovered from plists without a `[[service]]` entry |
| `scan_dirs` | The three launchd directories listed under Install | Directories to scan for plists |
| `exclude_prefixes` | List below | Skip unregistered services whose labels start with these prefixes |

The default prefixes are `com.apple.`, `com.google.`, `com.adobe.`, `com.microsoft.`, `com.oracle.`, `com.docker.` and `homebrew.mxcl.`. To include a particular Homebrew service, add its label in a `[[service]]` entry. Press `H` in NORMAL or CONTROL to hide or show the unregistered services that passed the filter. An empty `scan_dirs` or `exclude_prefixes` array selects the defaults.

## Shell commands

| Command | Output or action |
| --- | --- |
| `svcctl` | Open the service list |
| `svcctl --init` | Create the initial configuration |
| `svcctl --selftest` | Print service status, ports and process metrics. Send a curl request for each configured proxy. |
| `svcctl --power` | Print sleep findings and raw `pmset` output |
| `svcctl --version` or `svcctl -v` | Print the version |
| `svcctl --help` | List command-line options |

## Acknowledgments

Thanks to the [linuxdo](https://linux.do/) community for the discussions, tips and feedback that have helped improve svcctl.
