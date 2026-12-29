# Changelog

All notable changes to the **FYRNOX** project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

---

## [1.3.1] - 2026-12-29

### Added
- **Safe In-Place Installer Upgrade (#30):** Replaced forced `taskkill /F` and direct in-place overwrites in `cmd/installer/main.go` with a pure-Go Win32 named shutdown event handshake (`Local\FYRNOX_GracefulShutdown` in `cmd/fyrnox/shutdown_event_windows.go`), exclusive file-lock detection with an 8-second bounded wait and `Retry / Cancel` fallback for older running versions (exit `2` in `-silent` mode), staged `.tmp.<pid>` + `Sync()` atomic binary replacement (`cmd/installer/upgrade.go`), and `preserveAutoStartPath()` to keep existing `HKCU\...\Run\Fyrnox` entries (and `--minimized`) intact.

### Changed
- **Settings `Check for Update` → Direct Project README Redirect (#30):** Moved the single `Check for Update` button and inline status row into **System Tray, Startup & Updates** alongside `Auto-check for Updates`, added an explicit `Open Project README` button (`https://github.com/yousefkiamozafari/FYRNOX#readme`) in Settings and the top update banner, hardened `isAllowedReleaseURL()` with `net/url.Parse` (rejecting query strings, userinfo, backslashes, `..`, and unapproved fragments), and refreshed live `latestUpdateStatus` inside `applyLanguage()` so EN↔FA toggles preserve update messages.

### Notes
- **Upgrading from `v1.3.0`:** If `v1.3.0` is running when launching the `v1.3.1` installer, Setup displays a safe `Retry / Cancel` prompt once (since `v1.3.0` predates `Local\FYRNOX_GracefulShutdown`). Upgrades from `v1.3.1+` onward shut down cleanly and automatically.

---

## [1.3.0] - 2026-12-29

### Added
- **Token-Driven 4-Theme Liquid Glass Engine & Smart 3D Globe (#26):** Added semantic CSS themes (`ember`, `midnight`, `arctic`, `emerald`) with pre-paint bootstrap, backend persistence, 4-card visual swatch selector, `THEME_PALETTES` live synchronization with the Three.js 3D Globe (Fresnel shader uniforms, orbital rings, dot lattice, state-aware arcs, dual concentric exit-node beacon, shortest-angle rotation wrap), Connect button pulse feedback, `:focus-visible` outlines, and `prefers-reduced-motion` support.
- **Pure-Go Windows System Tray & Graceful Exit (#27):** Added build-tagged `WndProc` subclass helpers (`SetWindowLongPtrW` for `amd64`/`arm64`, `SetWindowLongW` for `386`), opt-in `minimize_to_tray` (default `false`), `--minimized` startup flag, native `Quick Switch` submenu (favorites + recents), and unified `sync.Once`-guarded graceful shutdown replacing raw `os.Exit(0)` on tray exit.
- **Fastest Server, Favorites & Start with Windows (#27):** Added one-click bounded concurrent Fastest Server selection (`/api/servers/fastest`), server pinning (`favorite_servers`, `Favorites` filter chip, `/api/servers/favorite`), and `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\Fyrnox` auto-start management with clean removal in `cmd/uninstaller`.
- **Non-Blocking GitHub Release Update Checker (#27):** Added `cmd/fyrnox/updater.go` (`auto_check_updates` default `true`, 6h cache, 8s timeout, SemVer comparator, strict URL validation, manual Check for Updates button, and dismissible update banner).
- **Dynamic-Session WFP Kill Switch — Wintun TUN Only (#28):** Added verified Microsoft SDK IPv4 layer GUIDs (`ALE_AUTH_CONNECT_V4`, `OUTBOUND_TRANSPORT_V4`, `OUTBOUND_IPPACKET_V4`) and `EnableFullKillSwitch()` using strictly `FWPM_SESSION_FLAG_DYNAMIC` (38 fail-safe filters auto-purged by BFE on crash/termination; disabled in System Proxy mode; no persistent `netsh` fallback).
- **Live Exit IP Verification & Local Usage/Session History (#28):** Added cancellable tunnel-routed `ExitVerifier` (`exit_ip`, `exit_country`, `exit_city`, `exit_isp`, `exit_status`) and atomic `UsageHistoryStore` (`usage_history.json`, 90-day daily buckets, 50-session cap, `/api/history`, `/api/history/clear`) with a 7-day stacked SVG bar chart and Recent Sessions table in Diagnostics.

### Fixed
- **v1.2.0 UI & Theme Defects (#26, #27):** Removed hardcoded `FYRNOX Desktop v1.0.4` in favor of dynamic `#about-version-label`, added and wired `#titlebar-status-pill` / `#titlebar-status-text`, replaced fixed sparkline bounds with auto-scaling, fixed `#floating-mini-hud` traffic fields (`speed_down_human`/`speed_up_human`), synced `.connect-power-icon svg` stroke with `var(--accent-primary)`, and prevented pinned slow favorites from receiving a false `RECOMMENDED` badge.
- **WFP Address Mask Enum Values (#28):** Corrected `FWP_V4_ADDR_MASK` (`0x100` / `256`) and pre-existing `FWP_V6_ADDR_MASK` (`21` → `0x101` / `257`) per Microsoft `fwptypes.h`.
- **Review Hardening:** Hardened `isAllowedReleaseURL()` with `net/url.Parse` (rejects userinfo, backslashes, and `..` path traversal) and added per-endpoint timeout slicing in `ExitVerifier.VerifyNow()` so a hung endpoint cannot starve fallback lookups.

### Notes
- **ARM64 `.syso` Resource:** `windows/arm64` binaries compile cleanly with matched `wintun_arm64.dll` (`0xAA64`) and `WebView2Loader.dll`; no `.syso` icon resource is embedded on ARM64 because no ARM64 windres/rsrc compiler is present on the build host.
- **Live WFP Acceptance Gate:** Automated tests validate WFP filter structures, layer-condition matrices, dynamic flags, and abort rollback via mocks; live kernel packet-blocking validation requires an isolated Admin Windows VM.

---

## [1.2.0] - 2026-12-26

### Added
- **Isolated WebView2 Browser Sign-In (`-browser-signin`):** Ephemeral WebView2 subprocess with scoped loopback `SignInProxy` (`127.0.0.1:0`, HTTPS `:443` host allowlist), `fxaccounts:login` WebChannel origin validation, one-time state tokens, session verification polling with fast-fail on rejection, OAuth exchange, and temporary session destruction (`browser_signin.go`, `signin_proxy.go`, `cmd/fyrnox/browser_signin_windows.go`).
- **Typed Auth Error Classification & Redaction:** Added `auth_errors.go` (`AuthError`, `ClassifyAuthError`, `RedactAuthSecrets`) and API routes `/api/login/browser/{start,status,complete,cancel}`.
- **Windows ARM64 Release Packaging:** Extended `scripts/build_dist.ps1` to build and PE-verify Portable (`.zip`) and Installer (`.exe`) packages for `amd64`, `arm64`, and `386` with `dist/SHA256SUMS.txt`.
- **Flagship Bilingual README & Animated Visuals:** Rewrote `README.md` with custom GitHub-compatible animated SVGs (`docs/assets/fyrnox-hero.svg`, `docs/assets/fyrnox-architecture.svg`), real captured screenshots across all 4 tabs, and separate English and RTL Persian sections.

### Fixed
- **Direct FxA / Fastly Alignment:** Unified `FirefoxUserAgent()` and `Accept-Encoding: identity` in `fastly.go`, added whitespace-tolerant `init(...)` parsing, safe metadata logging on 406/errors, and OAuth PKCE (`S256`) fallback in `fxa.go`.
- **UI, Globe & Layout Fixes:** Removed remaining `42 ms` fallbacks and fake initial quota values (`8.7 / 50.0 GB`), fixed `globe.js` badge selector (`#globe-exit-badge` → `#floating-exit-badge`), synced `#user-email-label` with live account status, fixed overlap between `#dash-user-badge` and `#main-nav-dock`, increased telemetry card height to contain sparklines, and added bottom scroll clearance for `.view-panel.active`.
- **Installer & Uninstaller Safety:** `cmd/installer/main.go` checks `os.WriteFile` errors, safely escapes PowerShell shortcut strings, includes `wintun.dll` in `EstimatedSize`, and checks WebView2 Runtime presence. `cmd/uninstaller/main.go` only clears WinINet proxy when pointing to FYRNOX ports (`20808/20809`).
- **Repository Hygiene:** Deduplicated `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS` in sign-in subprocess env, removed hardcoded local user paths from `scripts/*.ps1`, added `dist/`, `folderico-*.ico`, and debug dump patterns to `.gitignore`, and aligned `TestDisconnectSpeed` / `TestSelectServer_HotSwitchInvokesConnectFlow` timeouts.

---

## [1.1.0] - 2026-11-26

### Added
- **Native WinHTTP Control-Plane Transport & Firefox TLS Fingerprinting:** Added `winhttp_transport_windows.go`, `firefoxtls/`, and `tls_frag.go` for resilient FxA/Guardian/Fastly API transport.
- **3-Layer WFP IPv6 Leak Prevention & `RouteManager` (Pending VM Verification):** Added `cmd/fyrnox/wfp_windows.go`, `cmd/fyrnox/route_manager_windows.go`, and standalone `cmd/diagnostic-wfp` (`test_wfp_integration.exe`) for dynamic BFE filtering across `ALE_AUTH_CONNECT_V6`, `OUTBOUND_TRANSPORT_V6`, and `OUTBOUND_IPPACKET_V6` alongside `GetIpForwardTable2`/`GetBestRoute2` route tracking. *(Note: Full-Tunnel IPv6 leak prevention awaits final isolated-VM acceptance testing and packet capture before production sign-off).*
- **Safe Startup Route Recovery:** Added ownership-verified `RecoverOrphanedTunRoutes()` (`CleanupOrphanedFyrnoxRoutes`) inspecting IPv4 (`0.0.0.0/1`, `128.0.0.0/1`) and IPv6 (`::/1`, `8000::/1`) split routes via `FyrnoxTun` interface index, FYRNOX next-hop (`10.254.1.1`), or dead interface indices while preserving unrelated VPNs.
- **Single-Source Version Management:** Added `cmd/fyrnox/version.go` (`AppVersion = "1.1.0"`) with `-ldflags` injection across `cmd/fyrnox`, `cmd/installer`, `installer.iss`, and `scripts/build_dist.ps1`.

### Fixed
- **KillSwitchManager Error Propagation & IPv6 LAN Rules (D1):** `KillSwitchManager.Arm()` now enforces Admin privileges, verifies every `netsh advfirewall` rule, rolls back partial installations on error, and permits IPv6 loopback (`::1`) and link-local (`fe80::/10`) in `AllowLAN`.
- **IPv6 `VerifyTunCleanup()` Coverage (D2):** Extended `VerifyTunCleanup()` to inspect and clean lingering FYRNOX-owned IPv6 routes in addition to IPv4 routes.
- **Local API Security & Graceful Shutdown (D3):** Replaced unmanaged `http.ListenAndServe` with an owned `http.Server` and `Shutdown(ctx)` on exit; replaced wildcard CORS (`*`) with strict `127.0.0.1:<port>` / `localhost:<port>` `Host`, `Origin`, and `Sec-Fetch-Site` validation.
- **UI Telemetry & Exit IP Accuracy (D4/D5):** Fixed sparkline mappings to read `speed_down` / `speed_up`, removed the fabricated `42 ms` latency fallback in favor of `—`, and removed the fallback to physical `current_ip` when `exit_ip` is still verifying.
- **Server-Switch State Flicker & Connected Ping Integrity (D6):** Hot server switching now preserves `StateConnecting` without flashing `StateDisconnected`; `PingAllServers()` skips direct TCP sweeps while a tunnel is active so baseline latencies are not distorted.

---

## [1.0.6] - 2026-11-22

### Added
- **Proactive Token Expiration Validation:** Pre-flight validation (`freshRuntimeAuth`) in `cmd/fyrnox/engine.go` checking token validity and clock-skew safety margin ($\ge 120s$) before dispatching requests to Mozilla Guardian (`/api/v1/fpn/token`).
- **Decoupled Error Classification (HTTP 401 vs 403):** Introduced sentinel errors `ErrReauthRequired` and `ErrNotEntitled` in `fxa.go` and `guardian.go`.
- **Forced Token Refresh Primitive:** Added `ForceRefreshAndSaveTokens(ctx)` in `tokens.go` allowing one-shot forced token renewal after server-side Bearer token rejection.
- **Hermetic Token Lifecycle Test Suite:** Added 12 automated unit tests in `cmd/fyrnox/engine_auth_test.go` covering proactive renewal, controlled retry, error bubbling, 403 activation branching, concurrent thread safety, and rollback integrity.
- **Investigation Artifact:** Comprehensive technical report in `docs/reports/GUARDIAN_HTTP_401_INVESTIGATION.md`.

### Fixed
- **Mozilla Guardian HTTP 401 Rejections (#22):** Eliminated token expiration rejections by proactively renewing expired or nearing-expiration access tokens.
- **Invalid Activation Calls on 401:** Prevented erroneous Guardian activation attempts using already-rejected Bearer credentials.
- **Shadowed Refresh Token Failures:** Surfaced true underlying FxA session expiration (`ErrReauthRequired`) to the UI instead of generic Guardian 401 errors.
- **GitHub Issue Automation:** Integrated TLS 1.2/1.3 security protocol enforcement in `scripts/publish_github_issue.ps1`.

---

## [1.0.5] - 2026-11-17

### Added
- **Adaptive TLS ClientHello Fragmentation:** 2-stage fallback connection strategy in `cmd/fyrnox/core.go`. Automatically attempts standard TLS with bounded timeout $T_1 = \min(4.5s, R/2, R-3s)$ and transparently falls back to fragmented ClientHello when transport DPI interference or connection resets are detected, reserving $\ge 3s$ for Stage 2.
- **Strict TLS Error Classification:** `isEligibleTlsHandshakeFailure` filter distinguishes DPI handshake stalls/resets from terminal errors (certificate validation failure, hostname mismatch, context cancellation) to eliminate pointless retries.
- **Thread-Safe OAuth Token Lifecycle:** Concurrency-guarded token persistence (`tokenMu`, `refreshMu`) in `tokens.go` preserving existing `refresh_token` when Mozilla OAuth refresh responses omit it, guaranteeing zero session drops.
- **Hermetic Connection & Rollback Unit Tests:** In-memory mock doubles in `engine_test.go` allowing complete connection lifecycle and error-rollback testing without live network or external credentials.
- **Deterministic Exit Probe Failure Rollback Test:** Dedicated unit test (`TestConnectExitVerificationFailureRollback`) verifying state rollback to `StateError`, clearance of `ExitIP`, release of local SOCKS5/HTTP listeners, and non-blocking retry connectivity.
- **Aligned Multi-Architecture CI Toolchain:** Updated GitHub Actions CI and Release pipelines to Go `1.27.4`, matching repository `go.mod` specifications.

### Fixed
- **DPI Handshake Stalls on Anycast Endpoints:** Fixed connection hangs during initial TLS negotiation on Fastly edge servers across restrictive networks.
- **Silent Refresh Token Eviction:** Resolved defect where renewing an access token caused `refresh_token` to be overwritten with an empty string.
- **IPv6 Address Formatting in UDP Unit Tests:** Replaced `fmt.Sprintf("%s:%d", ...)` with `net.JoinHostPort` in `socks_udp_test.go` to eliminate `go vet` IPv6 diagnostics.

---

## [1.0.4] - 2026-11-06

### Added
- **Multi-Architecture Wintun Embedding:** Dedicated build-tagged embedding files (`wintun_embed_amd64.go`, `wintun_embed_386.go`, `wintun_embed_arm64.go`) bundling official 64-bit (427 KB), 32-bit (550 KB), and ARM64 (222 KB) Wintun drivers.
- **Automated Driver PE Validation Tests:** `wintun_embed_test.go` verifying DOS MZ magic, PE signature, machine type (`0x8664` vs `0x014C`), and runtime disk extraction.
- **Dynamic Build Script:** `scripts/build_dist.ps1` dynamically resolves repository root paths, eliminating hardcoded user profile dependencies.
- **100% Complete Persian (fa-IR) RTL Localization:** Full right-to-left layout, standard Persian typography, mirrored chevrons, and comprehensive dictionary covering all states and settings.
- **Liquid Glass Dark Theme:** Obsidian canvas (`#0B0D12`), frosted glass panels with `backdrop-filter: blur(20px)`, and neon orange `#FF6A00` / amber gold accents.
- **3D Fibonacci Dot-Matrix Globe:** Reconstructed spherical lattice with 26,000 points and Natural Earth vector borders without continent distortion; pauses rendering in background for zero GPU usage.
- **Parallel Ping Pool:** Concurrency-limited (6 workers) real-time TCP latency checks across all 35 edge nodes.

### Fixed
- **Proxy Deadlock on TUN Failure:** In `cmd/fyrnox/engine.go`, when `EnableTunMode` fails or lacks Administrator elevation, the engine now falls back gracefully to `SetSystemProxyWithBypass` without closing active local listeners, preventing internet outages.
- **Explicit Non-Admin TUN Error:** Converted silent `nil` return in `EnableTunMode` when `!IsAdmin()` into an explicit error so `engine.go` detects the failure and seamlessly activates System Proxy mode.
- **Explicit Wintun Error Propagation:** Converted silent `nil` returns in `tun_windows.go` (physical gateway detection, SOCKS5 upstream initialization, gVisor netstack creation) into explicit errors.
- **DNS Leak Prevention via DoH & SOCKS5 UDP Associate:** Full DNS tunneling using RFC 8484 and SOCKS5 UDP Associate to prevent ISP hijacking.
- **Hot-Reconnect Route Collision:** Clean teardown of existing tunnels, route loop prevention cleanup, and Windows DNS resolver cache flushing (`DnsFlushResolverCache`) during active server switches.

---

## [1.0.3] - 2026-10-25

### Added
- Monthly bandwidth quota tracking and session meter.
- Flagship differentiating features: LAN Proxy Sharing, Ping Shield QoS, panic key disconnect, and external service matrix test probes.
- Continuous 3D Slerp great-circle flight path routing on the globe.

### Fixed
- Idle jitter elimination on globe camera rotation.
- Instant disconnect logic ensuring complete listener teardown.

---

## [1.0.2] - 2026-10-22

### Added
- Live telemetry bar displaying download/upload speeds and connection duration.
- Kill switch toggle with automatic traffic blocking on unexpected disconnect.
- Auto-reconnect worker with exponential backoff.

### Fixed
- Frameless Win32 window drag, double-click maximize, and Aero Snap integration.
- Custom AppUserModelID registration to prevent generic taskbar grouping.

---

## [1.0.1] - 2026-10-19

### Added
- System-wide WinINet and WinHTTP proxy configuration.
- Local LAN bypass rules for `127.*`, `10.*`, `192.168.*`, and intranet domains.
- Native Inno Setup and custom Go-based self-contained installers.

### Fixed
- Console CMD window suppression using `-H windowsgui` subsystem flags.

---

## [1.0.0] - 2026-10-17

### Added
- Initial desktop release of FYRNOX for Windows.
- Direct authentication with Mozilla Firefox Accounts (FxA).
- Token retrieval from Mozilla Guardian API.
- Fastly MASQUE edge network proxy client supporting HTTP/2 and HTTP/3 (QUIC).
- Anti-censorship TLS ClientHello fragmentation (`sni` and `first_byte`).
- Basic local SOCKS5 (`127.0.0.1:20808`) and HTTP (`127.0.0.1:20809`) proxy listeners.
