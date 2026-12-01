<div align="center">

# svcctl

**See your Mac's background services. Take control from one terminal.**

Status · Service controls · Logs · Proxy checks · Sleep diagnostics

![macOS](https://img.shields.io/badge/platform-macOS-111827?logo=apple)
![Go](https://img.shields.io/badge/Go-1.24.2%2B-00ADD8?logo=go&logoColor=white)
![Version](https://img.shields.io/badge/version-0.2.0-22c55e)

[简体中文](README.md) | **English**

[Get svcctl for macOS](https://github.com/zihaveaDream/svcctl/releases)

[Get started](#-get-started) · [Screenshots](#-screenshots) · [Enhancements](#-implemented-enhancements) · [Keyboard guide](#-keyboard-guide) · [Report an issue](https://github.com/zihaveaDream/svcctl/issues)

</div>

Is that service running? Which port is it listening on? Does the proxy work? What's keeping your Mac awake?

`svcctl` is a terminal manager for macOS `launchd` services. See status, PID, CPU, memory, listening ports and recent logs in one place. Press `c` to enter CONTROL mode for service actions, diagnostics and config editing—without hunting for plist files or reconstructing `launchctl` commands.

Built for Mac users running proxy clients, local development services, sync jobs and background utilities through launchd. Powered by Go, [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss).

## 📸 Screenshots

These images capture **the actual v0.2.0 UI renderer with isolated demo fixtures**, rasterized into terminal-style PNGs. They are not captures of the host's services. The `demo` user, `org.example.*` services, PIDs, logs and diagnostic results are synthetic. The exit IP `203.0.113.42` is a documentation example, not a real network result or benchmark.

### Status, resource usage and recent logs in one view

![svcctl English overview: service list, details, resource usage and CONTROL shortcuts](docs/images/overview-en.png)

Find a service on the left, inspect it on the right, and follow the current mode's shortcuts at the bottom. User services and system daemons have distinct scopes.

### Check whether a proxy actually works

![svcctl English proxy diagnostics: exit IP, HTTP status and timings](docs/images/proxy-en.png)

Select a service and press `c` → `t`. svcctl first discovers that process's listening ports, tries SOCKS5 / HTTP proxy endpoints, and reports the exit IP, Google HTTPS check, timing and errors. Press `t` or `r` to retry.

### Find clues to why your Mac won't sleep

![svcctl English power diagnostics: sleep assertion findings and raw pmset output](docs/images/power-en.png)

Press `P` for readable explanations of sleep assertions alongside the original `pmset` output. This is a diagnostic aid, not a precise per-app energy meter.

## ✨ Implemented enhancements

Version 0.2.0 improves proxy diagnostics and feedback during service operations. The table also covers the everyday controls you can use alongside them.

| Enhancement | What it enables |
| --- | --- |
| **User and system services together** | Scan user LaunchAgents, global LaunchAgents and system LaunchDaemons; system changes use macOS administrator authorization |
| **NORMAL / JUMP / CONTROL modes** | Separate browsing, initial-letter navigation and actions, with mode-specific hints |
| **Restore points before changes** | Save state before start, stop, enable, disable or disable-and-stop; use `R` to restore the latest saved state |
| **Clear operation feedback** | Show pending start/stop/restart actions, prevent duplicate submissions and refresh on completion |
| **More efficient refreshes** | Share enabled-state queries and prevent periodic polls from overlapping |
| **Proxy tests using live ports** | No `proxy` setting required; prefer the selected service's listeners and cancel pending slow fallback probes after success |
| **Explicit port-probe results** | Distinguish pending, no listeners, success and failure |
| **Logs and config close at hand** | Recent-log previews, fullscreen stdout / stderr following, foreground editing and a restart prompt after service config changes |
| **Sleep / power diagnostics** | Combine pmset assertions, scheduled events and settings; show explanations before raw output |
| **Chinese and English UI** | Chinese by default, English optional; width-aware hints, selection-preserving sorts and scrollable help |

## 🚀 Get started

### Run on an Apple Silicon Mac

Download the [Apple Silicon executable](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/svcctl-v0.2.0-darwin-arm64) and the [SHA256 checksum file](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/SHA256SUMS.txt) from the [v0.2.0 release](https://github.com/zihaveaDream/svcctl/releases/tag/v0.2.0). Save both files in the same directory, then run:

```sh
shasum -a 256 -c SHA256SUMS.txt &&
chmod +x svcctl-v0.2.0-darwin-arm64 &&
./svcctl-v0.2.0-darwin-arm64
```

On an Intel Mac, or if the assets are unavailable, build from source.

### Download and build from source

You need macOS, Git and a Go toolchain supporting the version declared in `go.mod` (**Go 1.24.2** currently). At runtime, svcctl uses macOS `launchctl`, `lsof`, `ps`, `curl`, `tail` and `pmset`.

```sh
git clone https://github.com/zihaveaDream/svcctl.git
cd svcctl
CGO_ENABLED=0 go build -mod=readonly -o svcctl .
./svcctl
```

Go builds the binary for your Mac’s architecture.

Optionally install into your user PATH, without `sudo`:

```sh
mkdir -p "$HOME/.local/bin"
install -m 755 svcctl "$HOME/.local/bin/svcctl"
export PATH="$HOME/.local/bin:$PATH"
svcctl --version
```

Add the `export PATH=...` line to `~/.zshrc` to make it available in future terminals.

<details>
<summary>Maintainer build: cross-compile in OrbStack Ubuntu</summary>

Run from the repository root on macOS. Ubuntu must have `/usr/local/go/bin/go` and access to the shared project directory:

```sh
orb -m ubuntu -w "$PWD" sh -lc \
  'GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 /usr/local/go/bin/go build -mod=readonly -o svcctl .'
file svcctl
./svcctl --help
```

The output should be `Mach-O 64-bit executable arm64`. Run it on macOS, not in Ubuntu. See [AGENTS.md](AGENTS.md) for the maintainer's build environment requirements.

</details>

### Your first session

1. Run `svcctl`. It scans the default directories even without a config file.
2. Select a familiar service with `j/k` or the arrow keys and inspect its status and recent logs.
3. Press `c` for CONTROL, then `p` to discover ports. If it is a proxy service, press `t` to test connectivity.
4. Use `q` to return. On the main screen, press `P` for sleep diagnostics or `?` for help.

The UI defaults to Chinese. For English, run `svcctl --init`, then set `language = "en"` at the top of `~/.config/svcctl/config.toml`, before the first `[[service]]` table. If the file already exists, edit it directly.

`--init` generates initial metadata from `~/Library/LaunchAgents` only. It **refuses to overwrite an existing config** and does not create or install services.

## ⌨️ Keyboard guide

The main screen starts in **NORMAL**. Press `f` for **JUMP** or `c` for **CONTROL**. Keys are case-sensitive: `S` starts, `s` stops; `p` probes ports, `P` opens power diagnostics.

| Mode | Key | Action |
| --- | --- | --- |
| Main screen, all modes | `j/k`, `↓/↑` | Select a service |
| Main screen, all modes | `?` / `Esc` | Open help / return to NORMAL |
| Main screen, all modes | `q` | Return to NORMAL from JUMP / CONTROL; quit from NORMAL |
| Global | `Ctrl-C` | Quit |
| NORMAL | `f` / `c` | Enter JUMP / CONTROL |
| NORMAL, CONTROL | `H` / `P` | Show or hide unregistered services / power diagnostics |
| JUMP | `A-Z` | Jump by initial; repeat to cycle matches. Uppercase avoids reserved keys |
| JUMP | `n` / `p` | Sort by name / PID; repeat to reverse, preserving selection |
| JUMP | `Enter` | Enter CONTROL |
| CONTROL | `S` / `s` / `r` | Start / stop / restart |
| CONTROL | `a` / `d` / `D` | Enable / disable / disable and stop |
| CONTROL | `R` | Restore this service's last saved state |
| CONTROL | `p` / `t` | Discover TCP LISTEN ports / test proxy |
| CONTROL | `l` | Fullscreen logs |
| CONTROL | `e` / `E` | Edit service config / svcctl config |
| CONTROL | `f` | Enter JUMP |

**Other screens:**

| Screen | Keys |
| --- | --- |
| Proxy results | `t/r` retry; `j/k`, arrows, `PageUp/PageDown`, `Home/End` scroll; `q/Esc` return and cancel pending tests |
| Logs | `f` switches stdout / stderr; `q/Esc` returns |
| Power diagnostics | `r` refreshes; `q/Esc` returns |
| Help | `j/k`, arrows, `PageUp/PageDown`, `Home/End` scroll; Space advances a page; `q/Esc/?` or other non-scroll keys return |
| After service config edits | `y/Y/Enter` restarts; `n/N/Esc/q` skips |

## 🧭 Understanding service state

| Indicator | Meaning |
| --- | --- |
| Green `●` | Running, with a PID |
| Gray `○` | Not currently running; inspect details for the state |
| Red `✗` | Crashed |
| Yellow `⚠` | Registered in config, but its plist was not found |

**Registered does not mean loaded.** A registered service has a `[[service]]` entry in svcctl's config. An unregistered service was discovered only from a plist and appears dimmed. This is separate from launchd loading or runtime state.

**Enabled does not mean running.** `a` changes the enabled state; `S` starts the service. `d` does not guarantee an already-running process stops immediately; use `D` to disable and stop together.

**Restore points have a defined scope.** `S/s/a/d/D` save running state, enabled state and the plist path before acting; a failed save aborts the action. Restart (`r`) does not save a restore point. Successful restoration (`R`) removes the record. Restore points do not back up plist or service config contents and are not a full snapshot history.

## ⚙️ Configuration

Default location: `~/.config/svcctl/config.toml`. A config file is optional; top-level fields can be omitted.

```toml
language = "en"
refresh_interval = "2s"
log_preview_lines = 5
show_unregistered = true

[[service]]
label = "org.example.hysteria"
display = "Hysteria"
description = "My proxy client"
ports = [1080]
proxy = "socks5h://127.0.0.1:1080"
config_path = "/Users/demo/.config/hysteria/client.yaml"

[[service]]
label = "org.example.api"
display = "Local API"
ports = [8080]
```

Replace the example labels and paths with your own. `[[service]]` adds metadata; it does not install a service. Use full paths for custom path values instead of relying on `~` or environment-variable expansion.

### Top-level fields

| Field | Default | Meaning |
| --- | --- | --- |
| `language` | `"zh"` | `"zh"` Chinese or `"en"` English; other values cause an error |
| `refresh_interval` | `"2s"` | Status polling interval; at least `1s` is recommended |
| `log_preview_lines` | `5` | Number of recent-log preview lines |
| `show_unregistered` | `true` | Initial visibility of unregistered services; toggle with `H` |
| `scan_dirs` | Three directories below | Plist scan directories; omitted or empty arrays use defaults |
| `exclude_prefixes` | Listed below | Label prefixes excluded for unregistered services; omitted or empty arrays use defaults |

Default scan directories: `~/Library/LaunchAgents`, `/Library/LaunchAgents`, `/Library/LaunchDaemons`. The default user path is constructed from the current HOME.

Default excluded prefixes: `com.apple.`, `com.google.`, `com.adobe.`, `com.microsoft.`, `com.oracle.`, `com.docker.`, `homebrew.mxcl.`. **Explicit `[[service]]` entries bypass prefix exclusions.** `H` only changes visibility of unregistered services already included in the list; it cannot reveal excluded entries. Register a particular service or adjust the prefix list to include it.

### `[[service]]` fields

| Field | Meaning |
| --- | --- |
| `label` | The actual launchd label in the plist; supply it for each entry |
| `display` | Friendly name; defaults to the last segment of the label |
| `description` | Custom description overriding automatic detection |
| `ports` | Expected ports for display and proxy-test fallback when no live listeners are found |
| `proxy` | Optional proxy URL used by `--selftest` and as an interactive fallback when no ports are available |
| `config_path` | File opened by `e`; can also be detected from plist `-c` / `--config` arguments |

Interactive proxy testing uses **this service's live TCP listeners → its configured `ports` → its configured `proxy`**. It never borrows another service's proxy config. A configured URL matching a local listener can preserve its protocol and credentials. Tests request `https://api.ip.sb/ip` and `https://www.google.com`.

Place `language` before the first `[[service]]` table. Edits made through CONTROL → `E` apply after saving and leaving the editor; restart svcctl after external edits. Service names, descriptions and log contents are not automatically translated.

The editor is `$EDITOR`, falling back to `vim`, then `nano`. TUI refreshes pause while the foreground editor is active.

## 🛠️ Commands and troubleshooting

| Command | Purpose |
| --- | --- |
| `svcctl` | Open the TUI |
| `svcctl --init` | Generate config from user LaunchAgents; refuse to overwrite an existing file |
| `svcctl --selftest` | Print discovery, status, ports and configured-proxy curl diagnostics; queries real services and may access external sites |
| `svcctl --power` | Print sleep / power findings and raw pmset output |
| `svcctl --version` / `svcctl -v` | Print the version |
| `svcctl --help` | Show usage |

**Missing service?** Check scan directories, the `.plist` suffix, prefix exclusions and the `H` toggle. Config labels must match plist labels. Registered entries without a matching plist remain visible as missing.

**Unknown state?** Inspect the plist path, domain and permissions. Use the read-only query `launchctl print "gui/$(id -u)/<label>"`, or `launchctl print "system/<label>"` for a daemon. Unknown alone does not establish that a restart is needed.

**No logs?** Logging relies on plist `StandardOutPath` / `StandardErrorPath`. The first fullscreen log session defaults to stderr and reports an error if that path is absent. svcctl does not generate service logs or read macOS Unified Logging.

**Proxy test failed?** Confirm that the selected service is running and exposes a SOCKS5 / HTTP proxy, then check its upstream connection and target reachability. An ordinary HTTP API listener is not an HTTP proxy.

**System operations?** Changes to LaunchDaemons use macOS administrator authorization dialogs. svcctl manages existing launchd items; it is not a general process manager and has no plist-creation wizard. It does not remain running in the background after quitting.

When reporting a problem, include the svcctl version, macOS version, reproduction steps and sanitized errors. Remove personal paths, proxy credentials and exit IPs before sharing diagnostics, config files or screenshots.

## 🤝 Contributing

Share feedback through [Issues](https://github.com/zihaveaDream/svcctl/issues), or improve code, docs and translations through pull requests. See [AGENTS.md](AGENTS.md) for development conventions, Orb Ubuntu builds and test-storage isolation requirements.

## 🙏 Acknowledgments

Thanks to the [linuxdo](https://linux.do/) community for the discussions, shared knowledge and feedback that make the project's iteration more efficient.
