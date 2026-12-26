<div align="center">

![FYRNOX v1.2.0 — Liquid Glass Windows VPN Client](docs/assets/fyrnox-hero.svg)

<p>
  <a href="https://github.com/yousefkiamozafari/FYRNOX/releases/tag/v1.2.0"><img src="https://img.shields.io/badge/Release-v1.2.0-FF6A00?style=for-the-badge" alt="Release v1.2.0"></a>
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

**FYRNOX** is a Windows desktop VPN client written in **Go** with a frameless **WebView2** interface and a **Three.js** 3D holographic dot-matrix globe. It authenticates directly with your **Firefox Account** (either via direct API or an isolated embedded WebView2 **Browser Sign-In** fallback), obtains a proxy pass token from Mozilla Guardian, and routes traffic over Fastly's MASQUE edge network (`HTTP/2` and `HTTP/3 QUIC`) with adaptive TLS ClientHello fragmentation.

### 2. Visual Showcase

![FYRNOX Data Flow and Control Plane Architecture](docs/assets/fyrnox-architecture.svg)

| Dashboard & 3D Holographic Globe | Global Edge Servers |
| :---: | :---: |
| ![FYRNOX Dashboard](docs/assets/screen-dashboard.jpg) | ![FYRNOX Servers](docs/assets/screen-servers.jpg) |
| **Diagnostics & Live Logs** | **Settings & Routing Controls** |
| ![FYRNOX Diagnostics](docs/assets/screen-diagnostics.jpg) | ![FYRNOX Settings](docs/assets/screen-settings.jpg) |

### 3. Core Capabilities

- **Liquid Glass Interface (4 SPA Views):** Frameless obsidian dark theme (`#0B0D12` / `#17191D`) with warm amber (`#D9954B` / `#FF6A00`) and steel blue (`#83AFCB`) accents, floating navigation dock, five independent frosted telemetry cards, and full English / Persian (`fa-IR` RTL) localization.
- **Interactive 3D Holographic Globe:** Built with Three.js using a uniform spherical Fibonacci dot-matrix, offline Natural Earth vector boundaries, dynamic POP markers, great-circle tunnel arcs, and drag rotation with zero idle drift.
- **Dual Routing Modes:**
  - **System Proxy (Default, Standard User):** Local `SOCKS5` (`127.0.0.1:20808`) and `HTTP CONNECT` (`127.0.0.1:20809`) listeners with WinINet hooks and bypass rules.
  - **Wintun L3 TUN (Administrator):** Kernel-level virtual adapter powered by `tun2socks/v2` (gVisor userspace netstack) with architecture-matched embedded `wintun.dll`, safe ownership-verified route recovery, and DNS flushing (`DnsFlushResolverCache`).
- **Firefox Account Browser Sign-In & Direct Auth:**
  - Direct API sign-in with native Windows **WinHTTP** transport, Firefox **uTLS** fallback, consistent `FirefoxUserAgent()` / `Accept-Encoding: identity`, and OAuth PKCE (`S256`) fallback on HTTP 406.
  - **Isolated Browser Sign-In Fallback:** Launches an ephemeral `-browser-signin` WebView2 subprocess routed exclusively through a loopback `SignInProxy` (`127.0.0.1:0`, HTTPS `CONNECT :443` allowlist only), completing CAPTCHA, email verification, or TOTP on `accounts.firefox.com` without altering Windows system proxy settings.
  - Structured error classification (`invalid_credentials`, `challenge_unavailable`, `rate_limited`, `proxy_unavailable`, `network_failure`, `server_unavailable`, `oauth_exchange_failed`) and secret redaction.
- **Split Tunneling & Routing Rules:** App-level bypass/proxy-only rules, domestic Iran direct routing toggle, Gaming Mode (MTU 1420), Kill Switch manager with atomic rollback, LAN proxy sharing, and global emergency panic hotkey (`Ctrl + Alt + Shift + X`).
- **Server Selection, Ping & Telemetry:** Real-time single-server latency ping (`GET /api/ping`), parallel batch ping sweep (paused while connected to preserve baseline latency), hot server switching without flashing `disconnected`, live upload/download sparklines, and Monthly VPN Allowance tracking.
- **Hardened Local Control API:** Binds exclusively to `127.0.0.1` with strict `Host`, `Origin`, and `Sec-Fetch-Site` checks and bounded graceful shutdown.

### 4. System Architecture

| Layer | Implementation | Responsibility |
| :--- | :--- | :--- |
| **Frontend UI** | `cmd/fyrnox/web/` (`index.html`, `style.css`, `app.js`, `globe.js`) | WebView2 frameless UI, Three.js globe, SSE listener, EN/FA i18n |
| **Desktop Shell** | `cmd/fyrnox/main.go`, `window_windows.go`, `browser_signin_windows.go` | Win32 Acrylic chrome, system tray, isolated `-browser-signin` host |
| **Core Engine** | `cmd/fyrnox/engine.go`, `api.go`, `killswitch_windows.go`, `route_manager_windows.go` | Connection state machine, hot-reconnect, loopback REST/SSE API |
| **Auth & Control Plane** | `fxa.go`, `fastly.go`, `browser_signin.go`, `signin_proxy.go`, `auth_errors.go`, `winhttp_transport_windows.go`, `firefoxtls/` | FxA/Guardian auth, dedicated loopback CONNECT sign-in proxy, WinHTTP & uTLS |
| **Packaging** | `cmd/installer/`, `cmd/uninstaller/`, `scripts/build_dist.ps1`, `VERSION` | Single-source versioned Portable ZIPs & native Go Setup installers |

### 5. Download & Installation (`v1.2.0`)

Every release ships both **Portable (`.zip`)** and **Installer (`.exe`)** formats for all three Windows CPU architectures, paired with exact architecture-matched `wintun.dll` and `WebView2Loader.dll` dependencies:

| Architecture | Portable Package (No Install) | Installer Package (Desktop + Start Menu) | Matched `wintun.dll` PE |
| :--- | :--- | :--- | :---: |
| **Windows x64 (`amd64`)** | [`FYRNOX-v1.2.0-windows-amd64-portable.zip`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.2.0/FYRNOX-v1.2.0-windows-amd64-portable.zip) | [`FYRNOX-v1.2.0-windows-amd64-setup.exe`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.2.0/FYRNOX-v1.2.0-windows-amd64-setup.exe) | `0x8664` |
| **Windows ARM64 (`arm64`)** | [`FYRNOX-v1.2.0-windows-arm64-portable.zip`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.2.0/FYRNOX-v1.2.0-windows-arm64-portable.zip) | [`FYRNOX-v1.2.0-windows-arm64-setup.exe`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.2.0/FYRNOX-v1.2.0-windows-arm64-setup.exe) | `0xAA64` |
| **Windows x86 (`386`)** | [`FYRNOX-v1.2.0-windows-386-portable.zip`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.2.0/FYRNOX-v1.2.0-windows-386-portable.zip) | [`FYRNOX-v1.2.0-windows-386-setup.exe`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.2.0/FYRNOX-v1.2.0-windows-386-setup.exe) | `0x014C` |

- **Checksums:** Download [`SHA256SUMS.txt`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.2.0/SHA256SUMS.txt) from the release page.
- **Installer vs. Portable:**
  - **Installer (`setup.exe`):** Extracts to `%LOCALAPPDATA%\Programs\Fyrnox`, creates Desktop & Start Menu shortcuts, checks for WebView2 Runtime, and registers `Uninstall.exe` in Windows Installed Apps (per-user install, no admin required).
  - **Portable (`portable.zip`):** Unzip anywhere and run `Fyrnox.exe` directly without modifying shortcuts or Add/Remove Programs entries.
- **ARM64 Note:** `windows/arm64` binaries are compiled cleanly with matched `wintun_arm64.dll` (`0xAA64`) and `WebView2Loader.dll`; no `.syso` icon resource is embedded on ARM64 in this build because no ARM64 windres/rsrc compiler was installed on the release host.
- **Prerequisite:** **Microsoft Edge WebView2 Runtime** (pre-installed on Windows 11 and modern Windows 10; if missing, FYRNOX displays a notice and opens the local UI in your default browser).

#### Verify SHA-256 Checksum (PowerShell)

```powershell
Get-FileHash .\FYRNOX-v1.2.0-windows-amd64-setup.exe -Algorithm SHA256
# Compare output with the matching line in SHA256SUMS.txt
```

### 6. Usage Guide & Permissions

- **Standard User (Recommended for browsing):** Launch `Fyrnox.exe` normally. **System Proxy** mode works without elevation.
- **Administrator (Required for Wintun TUN):** Switch to **Wintun TUN** mode (or run as Administrator) to capture system-wide TCP/UDP traffic via the virtual L3 adapter. If launched without elevation, FYRNOX automatically falls back to System Proxy mode.
- **Signing In:** Open the Sign In modal. Use direct email/password sign-in, or click **Sign in with Browser** whenever Mozilla/Fastly presents a CAPTCHA, HTTP 406 challenge, or 2FA verification flow.
- **Uninstalling:** Run `Uninstall.exe` (or remove via Windows Settings → Apps). WinINet proxy settings are only cleared if they still point to FYRNOX's local proxy (`127.0.0.1:20808/20809`).

### 7. Building from Source

Prerequisites: **Go 1.27+** on Windows (`CGO_ENABLED=0` works out of the box).

```powershell
git clone https://github.com/yousefkiamozafari/FYRNOX.git
cd FYRNOX

# Run static checks and tests
go vet ./...
go test -count=1 ./...

# Build all Windows architectures (amd64, arm64, 386) + Portable ZIPs + Setup EXEs + SHA256SUMS.txt
.\scripts\build_dist.ps1
```

### 8. Security, Privacy & License

- **No telemetry SDKs or developer backend servers:** All credentials are stored locally at `%USERPROFILE%\.firefox-vpn-tokens.json` with restricted permissions. See [PRIVACY.md](PRIVACY.md).
- **WFP IPv6 Status:** Dynamic 3-layer WFP IPv6 leak-prevention code is included (`cmd/fyrnox/wfp_windows.go`) and unit-tested with mocks; native Windows BFE packet-capture validation in an isolated VM remains tracked separately before claiming production-verified IPv6 kill-switch guarantees.
- **Security disclosures:** See [SECURITY.md](SECURITY.md).
- **License:** Distributed under the [MIT License](LICENSE). Copyright © 2026 Yousef Kiamozafari.

---

<a id="persian"></a>

<div dir="rtl" align="right">

## مستندات فارسی

### ۱. معرفی FYRNOX و هدف فنی پروژه

**فایرناکس (FYRNOX)** یک کلاینت دسکتاپ متن‌باز برای ویندوز است که با هسته **Go**، رابط کاربری بدون فریم مبتنی بر **WebView2** و کره زمین هولوگرافیک سه‌بعدی **Three.js** ساخته شده است. این برنامه از طریق **حساب فایرفاکس (Firefox Account)** — هم به‌صورت مستقیم و هم از طریق پنجره ایزوله **ورود با مرورگر (Browser Sign-In)** — احراز هویت می‌کند، مجوز موقت پروکسی را از سرویس **Mozilla Guardian** می‌گیرد و ترافیک را از بستر **Fastly MASQUE** (`HTTP/2` و `HTTP/3 QUIC`) با فرگمنتیشن تطبیقی TLS عبور می‌دهد.

### ۲. قابلیت‌ها و امکانات کلیدی

- **رابط کاربری Liquid Glass در ۴ بخش مجزا:** تم تیره آبسیدین (`#0B0D12` / `#17191D`) با رنگ‌های تاکیدی کهربایی (`#D9954B` / `#FF6A00`) و آبی فولادی (`#83AFCB`)، داک شناور ناوبری، پنج کارت مستقل تله‌متری با نمودار لحظه‌ای و پشتیبانی کامل از زبان انگلیسی و فارسی راست‌به‌چپ (`fa-IR`).
- **کره هولوگرافیک سه‌بعدی (Three.js):** نمایش کره‌ای کاملاً متقارن با ماتریس نقطه‌ای فیبوناچی، مرزهای وکتوری آفلاین قاره‌ها و کشورها، قوس اتصال روی سطح کره و چرخش آزاد با ماوس بدون لرزش یا چرخش ناخواسته در حالت سکون.
- **دو حالت هدایت ترافیک:**
  - **System Proxy (پیش‌فرض، کاربر عادی):** راه‌اندازی شنونده‌های محلی `SOCKS5` (`127.0.0.1:20808`) و `HTTP CONNECT` (`127.0.0.1:20809`) با اتصال امن به WinINet و قوانین دور زدن شبکه داخلی.
  - **Wintun L3 TUN (نیازمند دسترسی Administrator):** کارت شبکه مجازی سطح هسته مبتنی بر `tun2socks/v2` (پشته gVisor) همراه با درایور `wintun.dll` منطبق با معماری پردازنده، پاک‌سازی کش DNS و بازیابی ایمن روت‌های متعلق به FYRNOX.
- **ورود با مرورگر (Browser Sign-In) و استحکام احراز هویت:**
  - مسیر مستقیم API با ترنسپورت بومی **WinHTTP**، فالبک **uTLS**، هدرهای هماهنگ فایرفاکس و مسیر جایگزین OAuth PKCE (`S256`) هنگام خطای `HTTP 406`.
  - در صورت مواجهه با CAPTCHA یا محدودیت ضدربات Fastly، گزینه **Sign in with Browser** یک پردازه مستقل WebView2 را با پروفایل موقت و یک پروکسی محلی بسیار محدود (`SignInProxy` روی `127.0.0.1:0` صرفاً برای دامنه‌های مجاز موزیلا/فایرفاکس و ورود گوگل/اپل روی پورت `443`) اجرا می‌کند، بدون آنکه تنظیمات پروکسی سیستم ویندوز را تغییر دهد.
  - دسته‌بندی دقیق خطاها (`invalid_credentials`، `challenge_unavailable`، `rate_limited`، `proxy_unavailable`، `network_failure` و...) و حذف خودکار توکن‌ها و رمزها از لاگ‌ها.
- **تونلینگ تفکیکی و قوانین مسیریابی:** تعریف برنامه‌های مستثنی یا اختصاصی در بخش تنظیمات، عبور مستقیم ترافیک داخلی ایران، حالت گیمینگ (`MTU 1420`)، Kill Switch با بازگشت خودکار در خطا، اشتراک‌گذاری پروکسی روی شبکه محلی (LAN) و کلید اضطراری پنهان‌سازی (`Ctrl + Alt + Shift + X`).
- **پینگ لحظه‌ای و مانیتورینگ سهمیه:** اندازه‌گیری پینگ تکی سرور فعال (`GET /api/ping`)، پینگ دسته‌ای هم‌زمان سرورها (متوقف هنگام اتصال فعال برای جلوگیری از تحریف تاخیر پایه)، جابه‌جایی سریع سرور بدون نمایش کاذب وضعیت `disconnected` و نمایش دقیق سهمیه ماهانه VPN.

### ۳. راهنمای دانلود و نصب (`v1.2.0`)

تمامی بسته‌ها برای هر سه معماری ویندوز در دو قالب **نسخه نصبی (`setup.exe`)** و **نسخه قابل حمل (`portable.zip`)** همراه با فایل‌های دقیقاً منطبق `wintun.dll` و `WebView2Loader.dll` منتشر شده‌اند:

| معماری سیستم | نسخه قابل حمل (Portable) | نسخه نصبی (Installer) | کد PE درایور `wintun.dll` |
| :--- | :--- | :--- | :---: |
| **ویندوز ۶۴ بیتی (`amd64`)** | [دانلود Portable x64](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.2.0/FYRNOX-v1.2.0-windows-amd64-portable.zip) | [دانلود Setup x64](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.2.0/FYRNOX-v1.2.0-windows-amd64-setup.exe) | `0x8664` |
| **ویندوز ARM64 (`arm64`)** | [دانلود Portable ARM64](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.2.0/FYRNOX-v1.2.0-windows-arm64-portable.zip) | [دانلود Setup ARM64](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.2.0/FYRNOX-v1.2.0-windows-arm64-setup.exe) | `0xAA64` |
| **ویندوز ۳۲ بیتی (`386`)** | [دانلود Portable x86](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.2.0/FYRNOX-v1.2.0-windows-386-portable.zip) | [دانلود Setup x86](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.2.0/FYRNOX-v1.2.0-windows-386-setup.exe) | `0x014C` |

- **فایل چک‌سام‌ها:** [`SHA256SUMS.txt`](https://github.com/yousefkiamozafari/FYRNOX/releases/download/v1.2.0/SHA256SUMS.txt)
- **تفاوت نسخه نصبی و Portable:**
  - **نسخه نصبی (`setup.exe`):** برنامه را در `%LOCALAPPDATA%\Programs\Fyrnox` نصب می‌کند، میان‌بر دسکتاپ و منوی استارت می‌سازد، وجود **WebView2 Runtime** را بررسی می‌کند و `Uninstall.exe` را در لیست برنامه‌های ویندوز ثبت می‌کند (بدون نیاز به دسترسی ادمین).
  - **نسخه قابل حمل (`portable.zip`):** کافی است فایل را استخراج کرده و `Fyrnox.exe` را اجرا کنید.
- **یادداشت معماری ARM64:** باینری‌های `arm64` با `wintun_arm64.dll` و `WebView2Loader.dll` منطبق ساخته شده‌اند؛ در این نسخه به‌دلیل نبود ابزار کامپایل `.syso` برای ARM64 روی سیستم بیلد، منبع آیکون داخلی فایل اجرایی ARM64 تعبیه نشده است.
- **پیش‌نیاز:** نصب بودن **Microsoft Edge WebView2 Runtime** (به‌صورت پیش‌فرض در ویندوز ۱۱ و ویندوز ۱۰ به‌روز موجود است).

#### بررسی صحت فایل با SHA-256

<div dir="ltr" align="left">

```powershell
Get-FileHash .\FYRNOX-v1.2.0-windows-amd64-setup.exe -Algorithm SHA256
```

</div>

### ۴. راهنمای اجرا، دسترسی ادمین و ساخت از سورس

- **کاربر عادی:** اجرای عادی `Fyrnox.exe` برای حالت **System Proxy** و مرورگرها کافی است.
- **دسترسی ادمین:** برای فعال‌سازی حالت **Wintun TUN** (مسیریابی کل ترافیک TCP/UDP سیستم)، برنامه را با **Run as Administrator** اجرا کنید؛ در غیر این صورت FYRNOX به‌صورت خودکار به حالت System Proxy بازمی‌گردد.
- **حذف برنامه:** برنامه `Uninstall.exe` تنها در صورتی تنظیمات پروکسی ویندوز را ریست می‌کند که پروکسی همچنان به پورت‌های محلی FYRNOX (`20808/20809`) اشاره داشته باشد.
- **کامپایل از سورس‌کد (نیاز به Go 1.27+ روی ویندوز):**

<div dir="ltr" align="left">

```powershell
git clone https://github.com/yousefkiamozafari/FYRNOX.git
cd FYRNOX
go vet ./...
go test -count=1 ./...
.\scripts\build_dist.ps1
```

</div>

### ۵. حریم خصوصی، امنیت و لایسنس

- هیچ SDK ردیابی یا سرور واسط توسعه‌دهنده در برنامه وجود ندارد؛ اطلاعات نشست فقط روی سیستم شما در `%USERPROFILE%\.firefox-vpn-tokens.json` ذخیره می‌شود ([PRIVACY.md](PRIVACY.md)).
- زیرسیستم سه‌لایه WFP برای جلوگیری از نشت IPv6 در کد موجود و با تست‌های ماک بررسی شده است؛ تأیید نهایی آن روی ماشین مجازی ایزوله ویندوز به‌صورت جداگانه پیگیری می‌شود.
- منتشرشده تحت مجوز متن‌باز **[MIT License](LICENSE)** — توسعه‌دهنده: [یوسف کیامظفری](https://github.com/yousefkiamozafari).

</div>
