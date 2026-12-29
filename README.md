<div align="center">

![FYRNOX v1.3.1 — Liquid Glass Windows VPN Client](docs/assets/fyrnox-hero.svg)

<p>
  <a href="https://github.com/yousefkiamozafari/FYRNOX/releases/tag/v1.3.1"><img src="https://img.shields.io/badge/Release-v1.3.1-FF6A00?style=for-the-badge" alt="Release v1.3.1"></a>
  <img src="https://img.shields.io/badge/Platform-Windows%2011%20%7C%2010%20%7C%208.1%20%7C%207-0078D6?style=for-the-badge&logo=windows&logoColor=white" alt="Windows Platform">
  <img src="https://img.shields.io/badge/Arch-amd64%20%7C%20arm64%20%7C%20386-83AFCB?style=for-the-badge" alt="Architectures">
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.27">
  <img src="https://img.shields.io/badge/UI-WebView2%20%2B%20Three.js-D9954B?style=for-the-badge" alt="WebView2 and Three.js">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-22C55E?style=for-the-badge" alt="MIT License"></a>
</p>

<p>
  <strong><a href="#english">English Documentation</a></strong> &nbsp;|&nbsp; <strong><a href="#persian">مستندات فارسی</a></strong>
</p>

</div>

> [!NOTE]
> **Independent Open-Source Notice:** FYRNOX is an independent third-party Windows desktop client licensed under the [MIT License](LICENSE). It is **not** affiliated with, sponsored by, or endorsed by Mozilla Corporation, Mozilla Foundation, or Fastly, Inc.

---

<a id="english"></a>

## English Documentation

### 1. Executive Overview

**FYRNOX** is a Windows desktop VPN client written in **Go** (`CGO_ENABLED=0`, zero extra native deps) with a frameless **WebView2** interface and a **Three.js** 3D holographic dot-matrix globe. It authenticates with your **Firefox Account** (via direct API or an isolated embedded WebView2 **Browser Sign-In** fallback), obtains a proxy pass token from Mozilla Guardian, and routes traffic over Fastly's MASQUE edge network (`HTTP/2` and `HTTP/3 QUIC`) with adaptive TLS ClientHello fragmentation.

### 2. Visual Showcase

![FYRNOX Data Flow and Control Plane Architecture](docs/assets/fyrnox-architecture.svg)

| Connected Dashboard & 3D Globe (Ember Dark) | Favorites & Fastest Server |
| :---: | :---: |
| ![FYRNOX Dashboard](docs/assets/screen-dashboard.jpg) | ![FYRNOX Servers](docs/assets/screen-servers.jpg) |
| **Diagnostics, Usage Chart & Session History** | **4-Theme Engine & Startup Settings** |
| ![FYRNOX Diagnostics](docs/assets/screen-diagnostics.jpg) | ![FYRNOX Settings](docs/assets/screen-settings.jpg) |

### 3. Core Capabilities (`v1.3.1`)

- **4-Theme Liquid Glass Engine & Smart 3D Globe:** Token-driven dark themes (`Ember Dark`, `Midnight Obsidian`, `Arctic Glass`, `Emerald Pulse`) with pre-paint bootstrap, backend persistence, live visual swatch selector, `prefers-reduced-motion` support, and real-time Three.js 3D Globe sync (Fresnel rim shader, orbital rings, 26k Fibonacci dot lattice, state-aware arcs, dual concentric exit-node beacon, shortest-angle rotation, `aspectDiff === 0`).
- **Pure-Go Windows System Tray & Startup:** Build-tagged Win32 `WndProc` subclassing (`SetWindowLongPtrW` on `amd64`/`arm64`, `SetWindowLongW` on `386`), opt-in **Minimize to System Tray** (default `false`), `--minimized` startup flag, **Quick Switch** submenu (favorites + recents), unified graceful shutdown on tray exit, and **Start with Windows** (`HKCU\...\Run\Fyrnox`) with clean removal by `Uninstall.exe`.
- **Fastest Server & Favorite Pinning:** One-click bounded concurrent latency sweep (`/api/servers/fastest`), star/pin Favorites sorted to the top of Servers (`/api/servers/favorite`), and `Favorites` filter chip.
- **Non-Blocking GitHub Update Checker & Safe In-Place Upgrades:** Cached (6h TTL) SemVer check (`Check for Update` in Settings alongside `auto_check_updates`, explicit `Open Project README` link to `#readme`, strict `net/url.Parse` allowlist, never auto-downloads/executes binaries). Windows Setup supports safe in-place upgrades via Win32 `Local\FYRNOX_GracefulShutdown` handshake, lock-safe staged `.tmp` replacement, `Retry / Cancel` fallback for older versions, and full preservation of settings, tokens, history, and `Start with Windows`.
- **Dual Routing Modes & Dynamic WFP Kill Switch:**
  - **System Proxy (Default, Standard User):** Local `SOCKS5` (`127.0.0.1:20808`) and `HTTP CONNECT` (`127.0.0.1:20809`) listeners with WinINet hooks and bypass rules.
  - **Wintun L3 TUN (Administrator):** Kernel-level virtual adapter powered by `tun2socks/v2` (gVisor) with matched `wintun.dll`, ownership-verified route recovery, and DNS flushing.
  - **Fail-Safe Dynamic Kill Switch (Wintun TUN Only):** Uses strictly `FWPM_SESSION_FLAG_DYNAMIC` (38 IPv4+IPv6 filters with corrected `FWP_V4_ADDR_MASK = 0x100` / `FWP_V6_ADDR_MASK = 0x101`) so Windows BFE auto-purges filters on crash/exit; disabled in System Proxy mode with clear UI notice. *(Live kernel packet-blocking verification remains a manual isolated-VM gate.)*
- **Live Exit IP Verification & Local Usage History:** Cancellable tunnel-routed exit IP/geo verifier (`exit_ip`, `exit_country`, `exit_city`, `exit_isp`; resets to `—` on disconnect) plus atomic `usage_history.json` storing 90-day daily totals and up to 50 recent connection sessions inside **Diagnostics** with a theme-synced 7-day stacked SVG bar chart and Clear History.
- **Firefox Account Browser Sign-In & Direct Auth:** Native **WinHTTP** transport, Firefox **uTLS** fallback, OAuth PKCE (`S256`) fallback on HTTP 406, isolated `-browser-signin` WebView2 subprocess with loopback `SignInProxy` (`127.0.0.1:0`, HTTPS `:443` allowlist), typed error classification, and secret redaction.

### 4. System Architecture

| Layer | Implementation | Responsibility |
| :--- | :--- | :--- |
| **Frontend UI** | `cmd/fyrnox/web/` (`index.html`, `style.css`, `app.js`, `globe.js`) | 4-theme WebView2 UI, Three.js globe, usage SVG chart, EN/FA i18n |
| **Desktop Shell** | `cmd/fyrnox/main.go`, `tray_windows.go`, `tray_subclass_{64,32}.go`, `autostart_*.go`, `window_windows.go` | Win32 Acrylic chrome, pure-Go tray subclass, HKCU auto-start, graceful shutdown |
| **Core Engine & Privacy** | `cmd/fyrnox/engine.go`, `api.go`, `exit_verifier.go`, `usage_history.go`, `updater.go`, `wfp_*.go`, `tun_windows.go` | Connection state machine, tunnel-routed Exit IP, usage store, updater, dynamic WFP Kill Switch |
| **Auth & Control Plane** | `fxa.go`, `fastly.go`, `browser_signin.go`, `signin_proxy.go`, `auth_errors.go`, `winhttp_transport_windows.go`, `firefoxtls/` | FxA/Guardian auth, loopback CONNECT sign-in proxy, WinHTTP & uTLS |
| **Packaging** | `cmd/installer/`, `cmd/uninstaller/`, `scripts/build_dist.ps1`, `VERSION` | Single-source versioned Portable ZIPs & native Go Setup installers |

### 5. Download & Installation (`v1.3.1`)

Every release ships both **Portable (`.zip`)** and **Installer (`.exe`)** formats for all three Windows CPU architectures, paired with exact architecture-matched `wintun.dll` and `WebView2Loader.dll` dependencies:

| Architecture | Portable Package (No Install) | Installer Package (Desktop + Start Menu) | Matched `wintun.dll` PE |
| :--- | :--- | :--- | :---: |
| **Windows x64 (`amd64`)** | [`FYRNOX-v1.3.1-windows-amd64-portable.zip`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.3.1/FYRNOX-v1.3.1-windows-amd64-portable.zip) | [`FYRNOX-v1.3.1-windows-amd64-setup.exe`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.3.1/FYRNOX-v1.3.1-windows-amd64-setup.exe) | `0x8664` |
| **Windows ARM64 (`arm64`)** | [`FYRNOX-v1.3.1-windows-arm64-portable.zip`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.3.1/FYRNOX-v1.3.1-windows-arm64-portable.zip) | [`FYRNOX-v1.3.1-windows-arm64-setup.exe`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.3.1/FYRNOX-v1.3.1-windows-arm64-setup.exe) | `0xAA64` |
| **Windows x86 (`386`)** | [`FYRNOX-v1.3.1-windows-386-portable.zip`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.3.1/FYRNOX-v1.3.1-windows-386-portable.zip) | [`FYRNOX-v1.3.1-windows-386-setup.exe`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.3.1/FYRNOX-v1.3.1-windows-386-setup.exe) | `0x014C` |

- **Checksums:** Download [`SHA256SUMS.txt`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.3.1/SHA256SUMS.txt) from the release page.
- **Installer vs. Portable:**
  - **Installer (`setup.exe`):** Installs to `%LOCALAPPDATA%\Programs\Fyrnox`, creates Desktop & Start Menu shortcuts, checks WebView2 Runtime, and registers `Uninstall.exe` (which also cleans up `HKCU\...\Run\Fyrnox` and FYRNOX-owned WinINet proxy settings).
  - **Portable (`portable.zip`):** Unzip anywhere and run `Fyrnox.exe` directly.
- **ARM64 Note:** `windows/arm64` binaries ship with matched `wintun_arm64.dll` (`0xAA64`) and `WebView2Loader.dll`; no `.syso` icon resource is embedded on ARM64 because no ARM64 windres/rsrc compiler was installed on the release host.
- **Prerequisite:** **Microsoft Edge WebView2 Runtime** (pre-installed on Windows 11 and modern Windows 10).

#### Verify SHA-256 Checksum (PowerShell)

```powershell
Get-FileHash .\FYRNOX-v1.3.1-windows-amd64-setup.exe -Algorithm SHA256
# Compare output with the matching line in SHA256SUMS.txt
```

### 6. Building from Source

Prerequisites: **Go 1.27+** on Windows (`CGO_ENABLED=0` works out of the box).

```powershell
git clone https://github.com/yousefkiamozafari/FYRNOX.git
cd FYRNOX

go vet ./...
go test -count=1 ./...

# Build all Windows architectures (amd64, arm64, 386) + Portable ZIPs + Setup EXEs + SHA256SUMS.txt
.\scripts\build_dist.ps1
```

### 7. Security, Privacy & License

- **Local-only data:** Credentials live in `%USERPROFILE%\.firefox-vpn-tokens.json`; usage history lives in `%APPDATA%\Fyrnox\usage_history.json`. No telemetry SDKs or developer backend servers ([PRIVACY.md](PRIVACY.md)).
- **WFP Kill Switch Scope:** Dynamic-session WFP filtering (`FWPM_SESSION_FLAG_DYNAMIC`) is unit-tested with mocks; live kernel packet-blocking validation requires an isolated Administrator Windows VM.
- **Security disclosures:** [SECURITY.md](SECURITY.md).
- **License:** Distributed under the [MIT License](LICENSE). Copyright © 2026 Yousef Kiamozafari.

---

<a id="persian"></a>

<div dir="rtl" align="right">

## مستندات فارسی

### ۱. معرفی FYRNOX و هدف فنی پروژه

**فایرناکس (FYRNOX)** یک کلاینت دسکتاپ متن‌باز برای ویندوز است که با هسته **Go** (`CGO_ENABLED=0`)، رابط کاربری بدون فریم **WebView2** و کره زمین هولوگرافیک سه‌بعدی **Three.js** ساخته شده است. این برنامه از طریق **حساب فایرفاکس** (مستقیم یا از طریق پنجره ایزوله **Browser Sign-In**) احراز هویت می‌کند و ترافیک را از بستر **Fastly MASQUE** (`HTTP/2` و `HTTP/3 QUIC`) با فرگمنتیشن تطبیقی TLS عبور می‌دهد.

### ۲. قابلیت‌ها و امکانات کلیدی (`v1.3.1`)

- **موتور تم ۴‌گانه Liquid Glass و کره سه‌بعدی هوشمند:** چهار تم تیره (`Ember Dark`، `Midnight Obsidian`، `Arctic Glass`، `Emerald Pulse`) با bootstrap پیش از رندر، ذخیره‌سازی در بک‌اند، انتخابگر کارتی رنگی، پشتیبانی `prefers-reduced-motion` و همگام‌سازی زنده کره سه‌بعدی Three.js با حفظ دقیق `aspectDiff === 0`.
- **سینی سیستم خالص Go و اجرای خودکار با ویندوز:** پیاده‌سازی `WndProc` subclassing در هر سه معماری (`amd64`/`arm64`/`386`)، گزینه `Minimize to System Tray` (پیش‌فرض `false`)، فلگ `--minimized`، زیرمنوی `Quick Switch`، خروج ایمن یکپارچه و مدیریت `HKCU\...\Run\Fyrnox` با پاک‌سازی توسط `Uninstall.exe`.
- **سریع‌ترین سرور و علاقه‌مندی‌ها:** انتخاب سریع‌ترین سرور با پیمایش محدود و همزمان تاخیر (`/api/servers/fastest`) و پین علاقه‌مندی‌ها با فیلتر اختصاصی.
- **بررسی به‌روزرسانی GitHub و ارتقای امن درجا:** دکمه واحد `Check for Update` در تنظیمات همراه با `Open Project README` (هدایت مستقیم به `#readme` با اعتبارسنجی دقیق `net/url.Parse`؛ بدون دانلود یا اجرای خودکار). نصاب ویندوز از ارتقای درجا با رویداد `Local\FYRNOX_GracefulShutdown`، جابه‌جایی اتمیک فایل‌های موقت، پیام `Retry / Cancel` برای نسخه‌های قدیمی‌تر و حفظ کامل تنظیمات و `Start with Windows` پشتیبانی می‌کند.
- **دو حالت هدایت ترافیک و کیل‌سوئیچ پویا WFP:**
  - **System Proxy (پیش‌فرض، کاربر عادی):** شنونده‌های محلی `SOCKS5` (`20808`) و `HTTP CONNECT` (`20809`).
  - **Wintun L3 TUN (نیازمند Administrator):** آداپتور مجازی هسته مبتنی بر `tun2socks/v2` با درایور منطبق `wintun.dll`.
  - **کیل‌سوئیچ پویا (مخصوص Wintun TUN):** نشست پویا (`FWPM_SESSION_FLAG_DYNAMIC` با ۳۸ فیلتر IPv4+IPv6 و پاک‌سازی خودکار در کرش)؛ در حالت System Proxy غیرفعال است.
- **تایید زنده IP خروجی و تاریخچه مصرف محلی:** بررسی قابل‌لغو IP و موقعیت خروجی فقط از داخل تونل (`—` در قطع اتصال) و ذخیره اتمیک `usage_history.json` (۹۰ روز آمار روزانه و ۵۰ نشست اخیر) همراه با نمودار میله‌ای ۷ روزه SVG و جدول نشست‌های اخیر در بخش **Diagnostics**.

### ۳. راهنمای دانلود و نصب (`v1.3.1`)

| معماری سیستم | نسخه قابل حمل (Portable) | نسخه نصبی (Installer) | کد PE درایور `wintun.dll` |
| :--- | :--- | :--- | :---: |
| **ویندوز ۶۴ بیتی (`amd64`)** | [دانلود Portable x64](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.3.1/FYRNOX-v1.3.1-windows-amd64-portable.zip) | [دانلود Setup x64](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.3.1/FYRNOX-v1.3.1-windows-amd64-setup.exe) | `0x8664` |
| **ویندوز ARM64 (`arm64`)** | [دانلود Portable ARM64](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.3.1/FYRNOX-v1.3.1-windows-arm64-portable.zip) | [دانلود Setup ARM64](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.3.1/FYRNOX-v1.3.1-windows-arm64-setup.exe) | `0xAA64` |
| **ویندوز ۳۲ بیتی (`386`)** | [دانلود Portable x86](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.3.1/FYRNOX-v1.3.1-windows-386-portable.zip) | [دانلود Setup x86](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.3.1/FYRNOX-v1.3.1-windows-386-setup.exe) | `0x014C` |

- **فایل چک‌سام‌ها:** [`SHA256SUMS.txt`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.3.1/SHA256SUMS.txt)
- **یادداشت معماری ARM64:** باینری‌های `arm64` با `wintun_arm64.dll` و `WebView2Loader.dll` منطبق ساخته شده‌اند ولی به‌دلیل نبود ابزار کامپایل `.syso` روی سیستم بیلد، بدون آیکون داخلی `.syso` هستند.
- **بررسی صحت فایل (PowerShell):**

<div dir="ltr" align="left">

```powershell
Get-FileHash .\FYRNOX-v1.3.1-windows-amd64-setup.exe -Algorithm SHA256
```

</div>

### ۴. ساخت از سورس و لایسنس

<div dir="ltr" align="left">

```powershell
git clone https://github.com/yousefkiamozafari/FYRNOX.git
cd FYRNOX
go vet ./...
go test -count=1 ./...
.\scripts\build_dist.ps1
```

</div>

- اطلاعات نشست فقط به‌صورت محلی در سیستم شما ذخیره می‌شود ([PRIVACY.md](PRIVACY.md)).
- تست واقعی مسدودسازی بسته‌ها در WFP منحصراً باید در ماشین مجازی ایزوله Windows (Admin) انجام شود.
- منتشرشده تحت مجوز متن‌باز **[MIT License](LICENSE)** — توسعه‌دهنده: [یوسف کیامظفری](https://github.com/yousefkiamozafari).

</div>
