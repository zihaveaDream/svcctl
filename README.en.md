<div align="center">

<img src="docs/assets/svcctl.svg" width="88" height="88" alt="svcctl logo" />

# svcctl

**A terminal manager for macOS launchd services**

[简体中文](README.md) · English · [Download for Apple Silicon](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/svcctl-v0.2.0-darwin-arm64) · [v0.2.0 release](https://github.com/zihaveaDream/svcctl/releases/tag/v0.2.0)

[![Version v0.2.1](https://img.shields.io/badge/version-v0.2.1-2563a6?style=flat-square)](internal/buildinfo/version.go)
[![Go 1.24.2](https://img.shields.io/badge/Go-1.24.2-007d9c?style=flat-square&logo=go&logoColor=white)](go.mod)
[![Bubble Tea v1.3.10](https://img.shields.io/badge/UI-Bubble%20Tea%20v1.3.10-7257a8?style=flat-square)](go.mod)
[![Lip Gloss v1.1.0](https://img.shields.io/badge/Style-Lip%20Gloss%20v1.1.0-9a457d?style=flat-square)](go.mod)
[![macOS arm64](https://img.shields.io/badge/release-macOS%20arm64-34445b?style=flat-square&logo=apple&logoColor=white)](#install)

[Features](#features) · [Screenshots](#screenshots) · [Install](#install) · [Service controls](#service-controls) · [Diagnostics](#diagnostics) · [Configuration](#configuration) · [Commands](#commands-and-troubleshooting) · [Development](#development)

</div>

svcctl reads the LaunchAgent and LaunchDaemon plists on your Mac and shows their current state alongside their configuration and logs. For a local proxy, for example, you can follow its error log, restart the service after editing its config, then test the port its process actually opened. The interface is written in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss). The [Go module](go.mod) specifies Go 1.24.2.

## Features

- **Service discovery.** Start with the plists already on disk. The list distinguishes system daemons from agents in your login session. Register individual labels in TOML to give them recognizable names or keep them visible through the default filters.
- **Service controls and recovery.** Start a service, stop it, change its enabled setting or restore the state saved before the last change. macOS handles administrator authorization for changes in the system domain.
- **Process inspection.** Select a row for PID, elapsed time, CPU usage, resident memory and recent logs. Compare the expected ports in your config with the actual TCP listeners reported by `lsof`.
- **Proxy and sleep diagnostics.** Test SOCKS5 and HTTP proxy listeners from the selected row. Open the power view to identify active sleep assertions, their owners and scheduled wake events across the Mac.

## Screenshots

The v0.2.0 interface is shown with sample services, log lines and diagnostic results. Select an image to view it at full resolution.

[![Hysteria in CONTROL mode, showing its PID, listening port and recent logs](docs/images/overview-en.png)](docs/images/overview-en.png)

| Proxy test | Sleep assertions |
| :---: | :---: |
| [![Sample SOCKS5 listener, exit IP and separate HTTP results](docs/images/proxy-en.png)](docs/images/proxy-en.png) | [![DemoSync holding an idle sleep assertion and the matching pmset output](docs/images/power-en.png)](docs/images/power-en.png) |
| Port 1080 reaches both test sites via SOCKS5. | DemoSync is keeping the system awake during a transfer. |

## Install

The current source builds `svcctl v0.2.1`. See [Development](#development) to build it. The download links below are for `v0.2.0` and require repository access.

On an **Apple Silicon Mac**, download the [macOS arm64 executable](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/svcctl-v0.2.0-darwin-arm64) and the [SHA256 checksums](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/SHA256SUMS.txt) into the same directory. Verify and install from that directory:

```sh
shasum -a 256 -c SHA256SUMS.txt &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 755 svcctl-v0.2.0-darwin-arm64 "$HOME/.local/bin/svcctl"
```

```sh
export PATH="$HOME/.local/bin:$PATH"
svcctl --version
svcctl
```

Add the `export` line to `~/.zshrc` to keep `svcctl` on your path in future terminals. The app starts with its built-in defaults and uses macOS `launchctl`, `ps`, `lsof`, `tail`, `curl` and `pmset`. Select a service with the arrow keys, then press `c` and `p` to check its current TCP listeners. Intel Mac users can [build from source](#development). The UI defaults to Chinese. To use English, set `language = "en"` at the top of the [configuration file](#configuration).

## Service controls

### Discovery and state

| Plist directory | Services | launchd domain |
| --- | --- | --- |
| `~/Library/LaunchAgents` | Agents installed by the current user | `gui/<uid>` |
| `/Library/LaunchAgents` | Agents installed for all users, viewed in the current login session | `gui/<uid>` |
| `/Library/LaunchDaemons` | System daemons, marked `sys` | `system` |

The list uses green `●` for running, red `✗` for a stopped process with a nonzero last exit code and yellow `⚠` for a registered label with a missing plist. For a gray `○`, read **State** in the detail pane to distinguish a stopped service from an unknown state. A dimmed name means the service came from the scan and has no entry in the svcctl configuration.

Services with the same label in different domains appear on separate rows. A registration that matches both keeps both visible and leaves their metadata unchanged. Missing or invalid plists, conflicting sources in one domain and changes in directory classification block service actions. Press `?` and then `End` for paths and diagnostics.

### Main screen

The app opens in NORMAL mode. The footer shows the keys for the active mode and wraps to fit the terminal. Keys are case-sensitive.

| Mode | Keys | Action |
| --- | --- | --- |
| All three | `j` / `↓`, `k` / `↑` | Select the next or previous visible service |
| All three | `?`, `Esc`, `q`, `Ctrl-C` | Open help, return to NORMAL, back out one mode (quit from NORMAL), or quit immediately |
| NORMAL | `f`, `c` | Enter JUMP or CONTROL |
| NORMAL and CONTROL | `H`, `P` | Toggle unregistered services or open power diagnostics |
| JUMP | `A–Z` | Jump by initial and repeat to cycle. Uppercase letters avoid reserved lowercase keys |
| JUMP | `/` | Search names and label substrings. `Enter` applies the filter, `Esc` cancels and restores the selection. Press `/` then `Enter` to clear |
| JUMP | `n`, `p`, `Enter` | Sort by name, sort by PID or enter CONTROL. Repeat a sort key to reverse it and retain the selected service |
| CONTROL | `S`, `s`, `r` | Enable and start, stop or restart the selected service |
| CONTROL | `a`, `d`, `D`, `R` | Enable, disable, disable and stop, or restore saved state |
| CONTROL | `p`, `t`, `l` | Query the process's listening ports, test its proxy or follow its logs |
| CONTROL | `e`, `E`, `f` | Edit the service config, edit svcctl's config or enter JUMP |

Search accepts Chinese names. Combine space-separated filters, for example `sync domain:user state:running`. Choose `state:running`, `state:error` or `state:disabled` and `domain:user` or `domain:system`. With no matches, use `H` in NORMAL to show unregistered rows or `E` in CONTROL to edit the configuration.

To suspend a background job temporarily, select it, press `c`, then `D`. Lowercase `d` changes the enabled setting and leaves a running process alone. Before `S`, `s`, `a`, `d` or `D`, svcctl records the enabled setting, running state and plist path in `~/.config/svcctl/restore.json`. An unknown state or a failed save stops the action. The detail pane shows the time and state of the latest restore point. `R` checks the source, restores both settings and removes the record only after verifying the result. A newer record is preserved. An idle loaded job already satisfies a stopped target. If a job must run and never starts during verification, the restore point remains available. Restart (`r`) leaves the restore record intact. Plist contents and service configuration files are outside the restore point.

### Logs and editing

The detail pane reads recent lines from stderr first, then stdout if stderr yields no lines. Press `l` in CONTROL for a live log. The first session opens stderr and falls back to stdout if stderr is missing. It requests the last 200 lines and keeps up to 1,000 lines or 4 MiB of text, whichever comes first. `f` switches between the paths in `StandardErrorPath` and `StandardOutPath`. If the switch fails, the original stream stays active. Scrolling up pauses following and counts new lines. Return to the bottom to resume. Returning to the list stops the stream.

Press `e` to edit the selected service's config in `$EDITOR` (defaults to `vim`, then `nano` if vim is unavailable). The editor runs in the foreground. When it returns after a file change, press `y`, `Y` or `Enter` to restart, or `n`, `N`, `Esc` or `q` to keep the service running. Uppercase `E` opens svcctl's own TOML config and reloads it when you save and exit.

## Diagnostics

| View | Data and interpretation | Controls |
| --- | --- | --- |
| Proxy test | Tests the selected process's TCP listeners as SOCKS5 or HTTP proxies. Reports the exit IP from `https://api.ip.sb/ip` and the HTTPS result from `https://www.google.com`, with HTTP status, duration or an error for each request. | `t` or `r` retries. `j/k`, arrow keys, `PageUp/PageDown` and `Home/End` scroll. `q/Esc` returns and cancels outstanding work. |
| Power | Reads `pmset -g assertions` to identify sleep assertions and their owners. Findings include the corresponding raw lines, followed by available output from `pmset -g sched` and `pmset -g custom`. | `r` refreshes the snapshot. `Enter` jumps between a finding and its raw line. Unrecognized output is marked inconclusive. `q/Esc` returns. |
| Logs | Follows the service's configured stderr or stdout file. | `f` switches files. `q/Esc` returns. |
| Key reference | Lists keys for each mode and screen in the selected language. | `j/k`, arrows, page keys and `Home/End` scroll. Space advances a page. `q/Esc/?` returns. |

Both Logs and Power support `j/k`, arrow keys, `PageUp/PageDown` and `Home/End`.

Proxy testing starts with the selected service's live listening ports. If discovery yields none, it uses that service's configured `ports`. If that list is empty, it uses its `proxy` URL. Live probes use IPv4 or IPv6 loopback according to each listener. Specific non-loopback listeners are skipped. A configured proxy URL can supply the protocol and credentials for a matching local endpoint. The results screen masks credentials.

## Configuration

Run `svcctl --init` to create `~/.config/svcctl/config.toml`. Put top-level settings before the first `[[service]]` table. For example, this registers a local proxy by the exact `Label` in its plist:

```toml
language = "en"
refresh_interval = "2s"
log_preview_lines = 5
show_unregistered = true

[[service]]
label = "org.example.hysteria"
display = "Hysteria"
description = "Local SOCKS5 proxy"
ports = [1080]
proxy = "socks5h://127.0.0.1:1080"
config_path = "/Users/demo/.config/hysteria/client.yaml"
```

| Top-level key | Default | Meaning |
| --- | --- | --- |
| `language` | `"zh"` | Interface language, Chinese (`zh`) or English (`en`) |
| `refresh_interval` | `"2s"` | Interval between background status polls |
| `log_preview_lines` | `5` | Recent lines shown in the detail pane |
| `show_unregistered` | `true` | Show services discovered from plists even if they have no config entry |
| `scan_dirs` | The [three launchd directories](#discovery-and-state) | Directories to scan for plists. Use absolute paths for custom entries. Custom directories belong to the user domain. Changes are blocked if an embedded `/Library/LaunchDaemons/` path previously caused a different classification |
| `exclude_prefixes` | Prefixes below | Omit unregistered labels with matching prefixes |

The default excluded prefixes are `com.apple.`, `com.google.`, `com.adobe.`, `com.microsoft.`, `com.oracle.`, `com.docker.` and `homebrew.mxcl.`. An empty or omitted `scan_dirs` or `exclude_prefixes` array selects its defaults. To include a particular Homebrew service, register its label explicitly. The `H` key changes visibility after filtering.

| Service key | Meaning |
| --- | --- |
| `label` | Match an existing launchd item by its plist label |
| `display`, `description` | Override the name derived from the final label component and the description detected from the service |
| `ports` | Expected ports for display and for proxy tests when live listeners are unavailable |
| `proxy` | Optional proxy URL for `--selftest` and the interactive test's fallback |
| `config_path` | Absolute path opened by `e`. Otherwise svcctl checks `-c`, `-config`, `--config` and `--config=`. Relative arguments require an absolute `WorkingDirectory` |

Config changes saved with CONTROL → `E` take effect on return to the TUI. A failed reload keeps the previous configuration. Restart svcctl after editing the file from another application. Set a positive refresh interval, a unique nonblank label per service and ports from 1 to 65535. Unknown keys and intervals below one second produce warnings.

## Commands and troubleshooting

| Command | Result |
| --- | --- |
| `svcctl` | Open the service list |
| `svcctl --init` | Create an initial config from the current user's LaunchAgents. An existing file is preserved |
| `svcctl --selftest` | Print service status, port and process details. Services with a configured `proxy` also make a curl request to Google |
| `svcctl --selftest --offline` | Check configuration, local status, ports and processes. List skipped proxy requests |
| `svcctl --power` | Print sleep diagnostics and the raw pmset snapshot |
| `svcctl --version` / `-v` | Print `svcctl v0.2.1` for this source version |
| `svcctl --help` / `-h` | List command-line options |

Exit codes are `0` for success, `1` for command errors and `2` for invalid, conflicting or extra arguments. Argument validation precedes configuration access. Self-test reports `enabled=unknown` on query failure, keeps errors with their service and skips unresolved targets.

| Symptom | Where to look |
| --- | --- |
| A service is absent or shows `⚠` | Check its plist directory and `Label`. Review prefix exclusions and the `H` toggle. A warning icon means the configured label has no matching plist. |
| The state is unknown | Query launchd directly with `launchctl print "gui/$(id -u)/<label>"` or, for a system daemon, `launchctl print "system/<label>"`. Replace `<label>` with the actual label. |
| Logs report `no log path` | Check `StandardErrorPath` and `StandardOutPath`. At least one log file must exist and be readable. |
| A port is open but the proxy check fails | A TCP listener can be an ordinary application server. Check the selected service's proxy protocol, upstream connection and the two test sites in the result view. |
| The editor reports `no config_path` | Supply the service config's absolute path in its TOML entry, or check the config argument in its plist. |

## Development

For a native build on an Intel or Apple Silicon Mac, use Git and a Go toolchain that supports the module's Go 1.24.2 requirement:

```sh
git clone https://github.com/zihaveaDream/svcctl.git
cd svcctl
CGO_ENABLED=0 go build -mod=readonly -o svcctl .
./svcctl
```

The project's maintainer builds in OrbStack Ubuntu and tests the macOS binary on the host. From the repository root on macOS:

```sh
orb -m ubuntu -w "$PWD" /usr/local/go/bin/go test ./...
orb -m ubuntu -w "$PWD" sh -lc \
  'GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 /usr/local/go/bin/go build -mod=readonly -o svcctl .'
file svcctl
./svcctl --version
./svcctl --help
```

The expected artifact is an arm64 Mach-O executable. Service-control tests use a fake launchd controller and temporary restore-point files. See the [repository guide](AGENTS.md) for the build environment and test conventions.

| Source | Responsibility |
| --- | --- |
| [main.go](main.go), [cmd_init.go](cmd_init.go), [cmd_selftest.go](cmd_selftest.go), [cmd_power.go](cmd_power.go) | CLI entry, TUI startup and standalone commands |
| [internal/config](internal/config), [internal/discover](internal/discover) | Read TOML settings, scan plists and match configured labels |
| [internal/launchd](internal/launchd), [internal/restore](internal/restore) | Query and control services, persist restore points |
| [internal/probe](internal/probe), [internal/logtail](internal/logtail), [internal/power](internal/power) | Query ports and metrics, test proxies, follow logs and collect pmset output |
| [internal/ui](internal/ui), [internal/buildinfo](internal/buildinfo) | Terminal screens, key handling and version display |
| [docs/images](docs/images) | README images and their demo-data provenance |

## Changes in v0.2.1

- Services are identified by domain and label. State changes use fresh readings and verified recovery, with locks to coordinate multiple instances.
- Long lists keep the selection visible. JUMP supports combined filters, logs support scrollback and power findings link to their raw lines.
- Self-test shares queries per domain and offers offline mode. Proxy tests preserve listener address families. Stale process data clears when a PID changes or exits.

## Changes in v0.2.0

- The proxy results view uses live ports, reports both checks and supports retries. When a working candidate is selected, pending fallback probes are cancelled.
- Start, stop and restart display their pending state, reject repeated requests while busy and refresh on completion. Port discovery distinguishes an empty result from a failed lookup.
- Background polling reads the enabled-state table once per domain per snapshot and skips a periodic refresh while one is still running.
- The UI supports Chinese and English. Saving a language change from inside the app updates labels and help on return from the editor.

## Acknowledgments

Thanks to the [linuxdo](https://linux.do/) community for the discussions, tips and feedback that have helped improve svcctl.
