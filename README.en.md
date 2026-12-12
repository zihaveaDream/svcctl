<div align="center">

<img src="docs/assets/svcctl.svg" width="88" height="88" alt="svcctl logo" />

# svcctl

**A terminal manager for macOS launchd services**

[简体中文](README.md) · English · [v0.2.1 release notes](#changes-in-v021) · [Download for Apple Silicon](https://github.com/zihaveaDream/svcctl/releases)

[![Version v0.2.1](https://img.shields.io/badge/version-v0.2.1-2563a6?style=flat-square)](internal/buildinfo/version.go)
[![Go 1.24.2](https://img.shields.io/badge/Go-1.24.2-007d9c?style=flat-square&logo=go&logoColor=white)](go.mod)
[![Bubble Tea v1.3.10](https://img.shields.io/badge/UI-Bubble%20Tea%20v1.3.10-7257a8?style=flat-square)](go.mod)
[![Lip Gloss v1.1.0](https://img.shields.io/badge/Style-Lip%20Gloss%20v1.1.0-9a457d?style=flat-square)](go.mod)
[![macOS arm64](https://img.shields.io/badge/release-macOS%20arm64-34445b?style=flat-square&logo=apple&logoColor=white)](#install)

[Features](#features) · [Screenshots](#screenshots) · [Install](#install) · [Service controls](#service-controls) · [Diagnostics](#diagnostics) · [Configuration](#configuration) · [Commands](#commands-and-troubleshooting) · [Development](#development)

</div>

svcctl reads the LaunchAgent and LaunchDaemon plists on your Mac and shows their current state alongside their configuration and logs. For a local proxy, for example, you can follow its error log, restart the service after editing its config, then test the port its process actually opened. The interface is written in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss). The [Go module](go.mod) specifies Go 1.24.2.

**[Install v0.2.1](#install)** or [build it from source](#development) for offline diagnostics, combined filters and log scrollback. The older v0.2.0 binary ignores `--offline` after `--selftest` and can still send requests through configured proxies.

## Features

- **Service discovery.** Start with the plists already on disk. The list distinguishes system daemons from agents in your login session. Register individual labels in TOML to give them recognizable names or keep them visible through the default filters.
- **Service controls and recovery.** Start a service, stop it, change its enabled setting or restore the state saved before the last change. macOS handles administrator authorization for changes in the system domain.
- **Process inspection.** Select a row for PID, elapsed time, CPU usage, resident memory and recent logs. Compare the expected ports in your config with the actual TCP listeners reported by `lsof`.
- **Proxy and sleep diagnostics.** Test SOCKS5 and HTTP proxy listeners from the selected row. Open the power view to identify active sleep assertions, their owners and scheduled wake events across the Mac.

## Screenshots

The two `File Relay` rows belong to different domains. Hysteria is running, while its restore point shows the previous state, enabled and stopped. Both the live listener and the log show port `1080`. All three views use the v0.2.1 renderer and [isolated demo data](docs/images/README.md). Select an image to see it at full size.

[![Hysteria in CONTROL mode with live state, restore point, ports and logs](docs/images/overview-en.png)](docs/images/overview-en.png)

| Proxy test | Sleep assertions |
| :---: | :---: |
| [![Sample SOCKS5 listener, exit IP and separate HTTP results](docs/images/proxy-en.png)](docs/images/proxy-en.png) | [![DemoSync holding an idle sleep assertion and the matching pmset output](docs/images/power-en.png)](docs/images/power-en.png) |
| Port 1080 reaches both test sites via SOCKS5. | DemoSync is keeping the system awake during a transfer. |

## Install

### Install v0.2.1

Choose `v0.2.1` on [GitHub Releases](https://github.com/zihaveaDream/svcctl/releases) and download `svcctl-v0.2.1-darwin-arm64` and `SHA256SUMS.txt` into the same directory. From that directory, verify the checksum and install the binary. This replaces any existing copy at `~/.local/bin/svcctl`.

```sh
shasum -a 256 -c SHA256SUMS.txt &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 755 svcctl-v0.2.1-darwin-arm64 "$HOME/.local/bin/svcctl" &&
  "$HOME/.local/bin/svcctl" --version
```

### First run

Start the app with `"$HOME/.local/bin/svcctl"`. In zsh, use `export PATH="$HOME/.local/bin:$PATH"` to put the installation directory first on your path. If you [built from source](#development), use `./svcctl` in the build directory. The second command below runs the offline check only when the version matches.

```sh
svcctl --version
test "$(svcctl --version)" = 'svcctl v0.2.1' && svcctl --selftest --offline
```

Select a running service with the arrow keys, press `c` for CONTROL and `p` to inspect its listeners. Press `?` and then `End` to see full paths and diagnostics. The UI defaults to Chinese. Set `language = "en"` at the top of the [configuration file](#configuration) to switch to English.

The app uses built-in defaults when the file is absent. It calls the macOS tools `launchctl`, `lsof`, `ps`, `tail`, `curl` and `pmset`. Run it as a regular user. macOS requests administrator approval for changes to system daemons. Each authorization request can wait up to 120 seconds. Use `./svcctl` in place of `svcctl` below if the binary is not on your `PATH`.

<details>
<summary>Install the previous v0.2.0 release on Apple Silicon</summary>

These commands install the previous version at `~/.local/bin/svcctl`. With repository access, download the [macOS arm64 executable](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/svcctl-v0.2.0-darwin-arm64) and [SHA256 checksums](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/SHA256SUMS.txt) into the same directory. From that directory, verify and install the binary.

```sh
shasum -a 256 -c SHA256SUMS.txt &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 755 svcctl-v0.2.0-darwin-arm64 "$HOME/.local/bin/svcctl" &&
  "$HOME/.local/bin/svcctl" --version
```

This prints `svcctl v0.2.0`. In zsh, run `export PATH="$HOME/.local/bin:$PATH"` or add that line to `~/.zshrc` to keep the directory on your path.

</details>

## Service controls

### Discovery and state

| Plist directory | Services | launchd domain |
| --- | --- | --- |
| `~/Library/LaunchAgents` | Agents installed by the current user | `gui/<uid>` |
| `/Library/LaunchAgents` | Agents installed for all users, viewed in the current login session | `gui/<uid>` |
| `/Library/LaunchDaemons` | System daemons, marked `sys` | `system` |

Green `●` means running. Red `✗` indicates an abnormal exit. Yellow `⚠` flags a missing or invalid plist or conflicting sources. For a gray `○`, the detail pane distinguishes stopped, waiting and unknown states. The `off` marker means disabled, while `?` on a service row means the enabled setting is unknown. A dimmed row is unregistered. An exclamation mark in the title gives the number of configuration and scan warnings. Press `?` then `End` for the full details.

Services with the same label in different domains appear on separate rows. For example, `user/org.example.relay` and `system/org.example.relay` have separate state and restore points. A registration matching both keeps both visible and leaves the display name, paths, ports and proxy overrides unapplied. Missing or invalid plists, conflicting sources in one domain and changes in directory classification block service actions. Before a change, svcctl also checks the loaded path reported by launchd against the selected plist.

### Main screen

The app opens in NORMAL mode. The list scrolls with the selection. Small terminals prioritize the selected target, its state and the relevant keys. Keys are case-sensitive.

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

### Find and filter services

From NORMAL, press `f` and then `/`. Enter `sync domain:user state:running` to find running user agents whose names or labels contain “sync”. Substring matching is case-insensitive and supports Chinese. All space-separated terms must match. While typing, `n`, `p` and `q` enter text. `Backspace` deletes a character.

- `state:running` selects running jobs. `state:disabled` selects jobs confirmed to be disabled. A job can meet both conditions.
- `state:error` matches crashes, missing or invalid plists, conflicting sources and failed status queries.
- `domain:user` includes user and global LaunchAgents. `domain:system` selects LaunchDaemons.

`Enter` applies the filter and keeps you in JUMP. Press `Enter` again to enter CONTROL. `Esc` while typing restores the previous filter and selection. To clear the filter, press `/` then `Enter` in JUMP. If there are no matches, service actions are blocked. Use `H` in NORMAL to toggle unregistered rows or `E` in CONTROL to edit the configuration.

### Change and restore state

Each domain and label pair has one restore point. Before `S`, `s`, `a`, `d` or `D`, svcctl queries the current enabled and running states and saves them with the target, time and plist path in `~/.config/svcctl/restore.json`. An unknown reading or a failed save stops the action. A successful save replaces the previous record for that target. Restart (`r`) leaves it intact. Back up the plist and service configuration separately.

To suspend a running job temporarily, press `c` and then `D`. Press `R` to restore its state. The program verifies the domain, label and source, then skips steps whose targets are already met. For a disabled job that was running, it verifies that the process is running before disabling it as needed. A loaded job waiting for an event already meets a stopped target. Direct `s` and `D` commands unload the job.

When recovery requires a running process, svcctl waits up to five seconds to verify it. If an operation is interrupted, verification fails or another instance updates the record, the restore point stays on disk. For partial changes or cleanup errors, press `?` then `End` to inspect the steps and saved state before retrying `R`.

### Logs and editing

The detail pane reads recent lines from stderr first and tries stdout if stderr yields no lines. It reads up to 256 KiB from the end of each file. Press `l` in CONTROL for a live log. It opens `StandardErrorPath` first and falls back to `StandardOutPath` when stderr is missing. It requests 200 lines and keeps up to 1,000 lines or 4 MiB, whichever comes first. Lines longer than 1 MiB are marked as truncated.

Press `f` to switch streams. If opening the new source fails, the original stream stays active. Scrolling up pauses following and counts new lines. `End` resumes following. Returning to the list stops the stream.

Press `e` to edit the service configuration. Set `$EDITOR` to one executable name or path. If unset, svcctl tries `vim` and then `nano`. When the file contents change, check the service, domain and path in the prompt. Press `y`, `Y` or `Enter` to restart, or `n`, `N`, `Esc` or `q` to keep the edits and skip the restart. Uppercase `E` opens svcctl's own TOML configuration.

## Diagnostics

| View | Data and interpretation | Controls |
| --- | --- | --- |
| Proxy test | Tests the selected process's TCP listeners as SOCKS5 or HTTP proxies. Reports the exit IP from `https://api.ip.sb/ip` and the HTTPS result from `https://www.google.com`, with HTTP status, duration or an error for each request. | `t` or `r` retries. `j/k`, arrow keys, `PageUp/PageDown` and `Home/End` scroll. `q/Esc` returns and cancels outstanding work. |
| Power | Reads `pmset -g assertions` to identify sleep assertions and their owners. Findings include the corresponding raw lines, followed by available output from `pmset -g sched` and `pmset -g custom`. | `r` refreshes the snapshot. `Enter` jumps between a finding and its raw line. Unrecognized output is marked inconclusive. `q/Esc` returns. |
| Logs | Follows the service's configured stderr or stdout file. | `f` switches files. `q/Esc` returns. |
| Key reference | Lists keys for each mode and screen in the selected language. | `j/k`, arrows, page keys and `Home/End` scroll. Space advances a page. `q/Esc/?` returns. |

Both Logs and Power support `j/k`, arrow keys, `PageUp/PageDown` and `Home/End`.

Proxy testing starts with the selected process's actual listeners. If there is no PID, the query fails or no listeners are found, svcctl uses `ports` and falls back to `proxy` if that list is empty. IPv4 and IPv6 listeners use the corresponding loopback family. If all observed addresses are specific non-loopback addresses, the test stops and explains why.

A configured proxy URL can supply the protocol and credentials for a matching local endpoint. Results mask credentials. Up to three candidates run concurrently, with five seconds per request and twenty seconds for the interactive test. A PID change or process exit clears old metrics, listeners and test results.

## Configuration

Run `svcctl --init` to create `~/.config/svcctl/config.toml` from valid, uniquely identified services in `~/Library/LaunchAgents`. Initialization reports scan problems and preserves an existing file. Put top-level settings before the first `[[service]]` table. For example, this registers a local proxy by the exact `Label` in its plist:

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
| `language` | `"zh"` | Language for the interface and built-in self-test descriptions, Chinese (`zh`) or English (`en`) |
| `refresh_interval` | `"2s"` | Polling interval. An empty string written by older versions uses the default |
| `log_preview_lines` | `5` | Recent lines in the detail pane. Zero or negative values use the default |
| `show_unregistered` | `true` | Show services discovered from plists even if they have no config entry |
| `scan_dirs` | The [three launchd directories](#discovery-and-state) | Directories to scan for plists. Use absolute paths for custom entries. Custom directories belong to the user domain. Changes are blocked if an embedded `/Library/LaunchDaemons/` path previously caused a different classification |
| `exclude_prefixes` | Prefixes below | Omit unregistered labels with matching prefixes |

The default excluded prefixes are `com.apple.`, `com.google.`, `com.adobe.`, `com.microsoft.`, `com.oracle.`, `com.docker.` and `homebrew.mxcl.`. An empty or omitted `scan_dirs` or `exclude_prefixes` array selects its defaults. To include a particular Homebrew service, register its label explicitly. The `H` key changes visibility after filtering.

| Service key | Meaning |
| --- | --- |
| `label` | Match an existing launchd item by its plist label |
| `display`, `description` | Override the generated name and built-in description. By default, the name uses the final label component, adding the preceding component for generic suffixes such as `agent` or `helper` |
| `ports` | Expected ports for display and for proxy tests when live listeners are unavailable |
| `proxy` | Optional proxy URL for `--selftest` and the interactive test's fallback |
| `config_path` | Absolute path opened by `e`. Otherwise svcctl checks `-c`, `-config`, `--config` and `--config=`. Relative arguments require an absolute `WorkingDirectory`. Set `config_path` explicitly for interpreter commands or ambiguous paths |

Config changes saved with CONTROL → `E` take effect on return to the TUI. A failed reload keeps the previous configuration. Restart svcctl after editing the file from another application. Set a positive refresh interval, a unique nonblank label per service and ports from 1 to 65535. Unknown keys and intervals below one second produce warnings.

## Commands and troubleshooting

For an offline check, run `svcctl --version` first and confirm `svcctl v0.2.1`. The `--offline` flag is accepted only in `--selftest --offline`. Local `launchctl`, `lsof` and `ps` queries still run as needed.

| Command | Result |
| --- | --- |
| `svcctl` | Open the service list |
| `svcctl --init` | Create an initial config from the current user's LaunchAgents. An existing file is preserved |
| `svcctl --selftest` | Print service status, port and process details. Services with a configured `proxy` also make a curl request to Google |
| `svcctl --selftest --offline` | Check configuration, local status, ports and processes. List skipped proxy requests |
| `svcctl --power` | Print sleep findings in Chinese and raw pmset output |
| `svcctl --version` / `-v` | Print `svcctl v0.2.1` for this source version |
| `svcctl --help` / `-h` | List command-line options |

Exit codes are `0` for success, `1` for command errors and `2` for invalid, conflicting or extra arguments. Argument validation precedes configuration access. Self-test reports `enabled=unknown` if the enabled-state query fails, keeps errors with their service and skips unresolved targets. A completed self-test can return `0` even when an individual check failed. Read the `ERR`, `skipped` and HTTP results for each service.

| Symptom | Where to look |
| --- | --- |
| A service is absent or shows `⚠` | Check its plist directory and `Label`. Review prefix exclusions and the `H` toggle. Press `?` then `End` for missing plists, parse errors and conflicting source paths. |
| The state is unknown | Query launchd directly with `launchctl print "gui/$(id -u)/<label>"` or, for a system daemon, `launchctl print "system/<label>"`. Replace `<label>` with the actual label. |
| A service action stops | Check the domain, plist source and enabled state. If another instance is changing this service, wait for it to finish and check the state again. |
| Logs report `no log path` | Check `StandardErrorPath` and `StandardOutPath`. At least one log file must exist and be readable. |
| A port is open but the proxy check fails | A TCP listener can be an ordinary application server. Check the selected service's proxy protocol, upstream connection and the two test sites in the result view. |
| The editor reports `no config_path` | Supply the service config's absolute path in its TOML entry, or check the config argument in its plist. |

## Development

Start in the repository directory containing `go.mod` and the [v0.2.1 version definition](internal/buildinfo/version.go). On an Intel or Apple Silicon Mac, a compatible Go toolchain (1.24.2 or later) builds for the host architecture by default.

```sh
CGO_ENABLED=0 go build -mod=readonly -o svcctl . &&
  ./svcctl --version
```

Maintainers use the existing toolchain and cached dependencies in OrbStack Ubuntu. From the repository root on macOS, run the tests and cross-compile for Apple Silicon.

```sh
mkdir -p .tmp/v021-test &&
orb -m ubuntu -w "$PWD" sh -lc '
  export GOTOOLCHAIN=local GOPROXY=off
  export TMPDIR="$PWD/.tmp/v021-test" GOTMPDIR="$PWD/.tmp/v021-test"
  /usr/local/go/bin/go test -mod=readonly -count=1 ./... &&
  GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 /usr/local/go/bin/go build -mod=readonly -o svcctl .
' &&
file svcctl &&
./svcctl --version &&
./svcctl --help
```

Expect `Mach-O 64-bit executable arm64` and `svcctl v0.2.1`. See the [repository guide](AGENTS.md) for the full verification workflow and the [v0.2.1 design and acceptance record](docs/superpowers/specs/20261212-svcctl-v0.2.1-design.md) for implementation details in Chinese.

| Source | Responsibility |
| --- | --- |
| [main.go](main.go), [cmd_init.go](cmd_init.go), [cmd_selftest.go](cmd_selftest.go), [cmd_power.go](cmd_power.go) | CLI entry, TUI startup and standalone commands |
| [internal/config](internal/config), [internal/discover](internal/discover) | Read TOML settings, scan plists and match configured labels |
| [internal/launchd](internal/launchd), [internal/restore](internal/restore) | Query and control services, persist restore points |
| [internal/probe](internal/probe), [internal/logtail](internal/logtail), [internal/power](internal/power) | Query ports and metrics, test proxies, follow logs and collect pmset output |
| [internal/ui](internal/ui), [internal/buildinfo](internal/buildinfo) | Terminal screens, key handling and version display |
| [docs/images](docs/images) | README images and their demo-data provenance |

## Changes in v0.2.1

**Version and availability**

Local integration and macOS Apple Silicon acceptance checks finished on December 12, 2026. Find the Apple Silicon binary and `SHA256SUMS.txt` on [GitHub Releases](https://github.com/zihaveaDream/svcctl/releases).

**Highlights**

- Services with the same label in different domains appear separately. Changes check the source, and verified recovery preserves newer records written by other instances.
- Press `f` then `/` to combine name, label, state and domain filters. Long lists keep the selection visible. Logs count new lines during scrollback, and power findings link to their raw lines.
- `--selftest --offline` runs local checks only. Proxy tests preserve IPv4 and IPv6 listener families, and a PID change clears stale metrics and results.

**Upgrading**

Existing TOML and `restore.json` formats are unchanged. Before upgrading or rolling back, let operations finish, quit other versions and back up `~/.config/svcctl/config.toml` and `~/.config/svcctl/restore.json`. Older versions do not use the new restore locks. Check the configuration with offline self-test after upgrading. Scripts should handle exit code `2` for usage errors and `enabled=unknown`.

**Verification**

Unit tests, static analysis, the race detector and 20 rounds of concurrency tests passed. With 100 valid targets in two domains, both a refresh and a self-test issued 102 `launchctl` calls. macOS checks included four terminal sizes, log rotation, system daemon authorization and proxy connectivity.

**Known limits**

A restore point contains only the most recent saved state and path. When a restore point calls for a running process, recovery waits for a loaded on-demand job to run and retains the record on timeout. Tests for user-domain on-demand and short-lived jobs used simulated controllers. In the paired benchmark, rendering a list of 10 services took 39.93% longer and rendering a list of 1,000 services took 95.14% less time.

## Changes in v0.2.0

- The proxy results view uses live ports, reports both checks and supports retries. When a working candidate is selected, pending fallback probes are cancelled.
- Start, stop and restart display their pending state, reject repeated requests while busy and refresh on completion. Port discovery distinguishes an empty result from a failed lookup.
- Background polling reads the enabled-state table once per domain per snapshot and skips a periodic refresh while one is still running.
- The UI supports Chinese and English. Saving a language change from inside the app updates labels and help on return from the editor.

## Acknowledgments

Thanks to the [linuxdo](https://linux.do/) community for the discussions, tips and feedback that have helped improve svcctl.
