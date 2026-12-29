# FYRNOX v1.3.0 — Release Notes

[English](#english) | [فارسی](#persian)

---

<a id="english"></a>

## English

**FYRNOX v1.3.0** brings a complete 4-theme dark Liquid Glass UI synchronized with the Three.js 3D Globe, pure-Go Windows System Tray integration across all three Windows architectures, Fastest Server & Favorites workflow, Start with Windows with uninstaller cleanup, a non-blocking GitHub Release Update Checker, a fail-safe dynamic-session WFP Kill Switch (Wintun TUN only), Live Exit IP verification, and local Usage Analytics & Connection Session History. Zero new external Go dependencies; 100% `CGO_ENABLED=0`.

### What's New in v1.3.0
- **Theme Engine, Smart 3D Globe & UI Fixes ([#26](https://github.com/yousefkiamozafari/FYRNOX/issues/26)):**
  - 4 high-contrast dark Liquid Glass themes (`Ember Dark`, `Midnight Obsidian`, `Arctic Glass`, `Emerald Pulse`) with pre-paint bootstrap, backend persistence, legacy `"light"`/`"dark"` → `"ember"` migration, and visual swatch selector.
  - Real-time 3D Globe sync (Fresnel shader, orbital rings, dot matrix, state-aware arcs, dual concentric exit-node beacon, shortest-angle rotation, `prefers-reduced-motion` support) keeping exact spherical scale (`{1,1,1}`, `aspectDiff === 0`).
  - Fixed hardcoded `v1.0.4` About text, missing `#titlebar-status-text` element, clamped sparkline bounds, `#floating-mini-hud` field mapping, and Connect power icon theme stroke.
- **System Tray, Fastest Server, Favorites, Auto-Start & Updater ([#27](https://github.com/yousefkiamozafari/FYRNOX/issues/27)):**
  - Pure-Go Win32 `WndProc` subclassing (`SetWindowLongPtrW` on `amd64`/`arm64`, `SetWindowLongW` on `386`), opt-in `Minimize to System Tray` (default `false`), `--minimized` startup flag, `Quick Switch` submenu, and unified graceful shutdown on tray exit.
  - One-click bounded Fastest Server latency sweep, star/pin Favorites sorting to top (without mislabeling slow favorites as `RECOMMENDED`), and `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\Fyrnox` auto-start cleaned up by `Uninstall.exe`.
  - Non-blocking SemVer GitHub Releases update checker (`auto_check_updates` default `true`, 6h cache, strict `net/url`-validated GitHub URLs, dismissible banner; never downloads or runs binaries automatically).
- **Dynamic WFP Kill Switch, Live Exit IP & Usage History ([#28](https://github.com/yousefkiamozafari/FYRNOX/issues/28)):**
  - Dynamic-session WFP Kill Switch (`FWPM_SESSION_FLAG_DYNAMIC`, 38 IPv4+IPv6 filters with corrected `FWP_V4_ADDR_MASK = 0x100` / `FWP_V6_ADDR_MASK = 0x101`) strictly scoped to **Wintun TUN mode only** (disabled in System Proxy mode; auto-purged by Windows BFE on crash/termination; no persistent `netsh` fallback).
  - Non-blocking, cancellable Live Exit IP & geo verification routed strictly through the active tunnel (`—` when disconnected; never displays ISP IP).
  - Atomic local `usage_history.json` (90-day daily buckets, 50-session ring buffer) with KPI cards, 7-day stacked SVG chart, Recent Sessions table, and Clear History inside Diagnostics.

### Release Assets (`v1.3.0`)
- `FYRNOX-v1.3.0-windows-amd64-portable.zip` / `FYRNOX-v1.3.0-windows-amd64-setup.exe` (`0x8664`)
- `FYRNOX-v1.3.0-windows-arm64-portable.zip` / `FYRNOX-v1.3.0-windows-arm64-setup.exe` (`0xAA64`)
- `FYRNOX-v1.3.0-windows-386-portable.zip` / `FYRNOX-v1.3.0-windows-386-setup.exe` (`0x014C`)
- `SHA256SUMS.txt`

> **Notes:**
> - **ARM64 `.syso` Icon:** `windows/arm64` binaries ship with matched `wintun_arm64.dll` (`0xAA64`) and `WebView2Loader.dll` without an embedded `.syso` icon resource (no ARM64 windres/rsrc compiler available on the release host).
> - **WFP Verification Scope:** Live kernel-level WFP Kill Switch packet-blocking enforcement requires manual acceptance testing inside an isolated Administrator Windows VM; automated unit tests verify filter definitions, layer-condition rules, dynamic session flags, and rollback via mocks.

---

<a id="persian"></a>

<div dir="rtl" align="right">

## فارسی

نسخه **FYRNOX v1.3.0** شامل موتور تم ۴‌گانه شیشه‌ای (Liquid Glass) هماهنگ با کره سه‌بعدی Three.js، سینی سیستم خالص Go در هر سه معماری ویندوز، سریع‌ترین سرور و علاقه‌مندی‌ها، اجرای خودکار با ویندوز همراه با پاک‌سازی در `Uninstall.exe`، بررسی‌کننده غیرمسدودکننده به‌روزرسانی GitHub، کیل‌سوئیچ پویا مبتنی بر WFP (فقط Wintun TUN)، تایید زنده IP خروجی و آمار مصرف/تاریخچه اتصالات است. بدون هیچ وابستگی خارجی جدید و با پشتیبانی کامل `CGO_ENABLED=0`.

### مهم‌ترین تغییرات نسخه v1.3.0
- **موتور تم ۴‌گانه، کره سه‌بعدی هوشمند و رفع ایرادات UI ([#26](https://github.com/yousefkiamozafari/FYRNOX/issues/26)):**
  - چهار تم تیره شیشه‌ای (`Ember Dark`، `Midnight Obsidian`، `Arctic Glass`، `Emerald Pulse`) با bootstrap پیش از رندر، ذخیره‌سازی بک‌اند، نگاشت مقادیر قدیمی `"light"`/`"dark"` به `"ember"` و انتخابگر کارتی رنگی.
  - همگام‌سازی لحظه‌ای کره سه‌بعدی (شیدر Fresnel، حلقه‌ها، نقاط، کمان وضعیت‌محور، ضربان نود خروجی و کوتاه‌ترین زاویه چرخش) با حفظ دقیق `aspectDiff === 0`.
  - اصلاح نسخه هاردکد `v1.0.4`، اتصال `#titlebar-status-text`، مقیاس‌بندی خودکار sparkline، اصلاح فیلدهای `#floating-mini-hud` و همگام‌سازی رنگ آیکون دکمه Connect با تم فعال.
- **سینی سیستم، سریع‌ترین سرور، علاقه‌مندی‌ها، Auto-Start و به‌روزرسانی ([#27](https://github.com/yousefkiamozafari/FYRNOX/issues/27)):**
  - پیاده‌سازی `WndProc` subclassing خالص Go (`SetWindowLongPtrW` برای `amd64`/`arm64` و `SetWindowLongW` برای `386`)، گزینه `Minimize to System Tray` (پیش‌فرض `false`)، فلگ `--minimized`، زیرمنوی `Quick Switch` و خروج ایمن یکپارچه.
  - انتخاب سریع‌ترین سرور با تست همزمان و محدود تاخیر، پین علاقه‌مندی‌ها (بدون برچسب کاذب `RECOMMENDED`) و مدیریت `HKCU\...\Run\Fyrnox` با پاک‌سازی خودکار توسط `Uninstall.exe`.
  - بررسی‌کننده غیرمسدودکننده GitHub Releases (پیش‌فرض فعال، کش ۶ ساعته، اعتبارسنجی دقیق URL با `net/url` و بنر قابل بستن؛ بدون دانلود یا اجرای خودکار فایل‌ها).
- **کیل‌سوئیچ پویا WFP، تایید زنده IP خروجی و تاریخچه مصرف ([#28](https://github.com/yousefkiamozafari/FYRNOX/issues/28)):**
  - کیل‌سوئیچ پویا (`FWPM_SESSION_FLAG_DYNAMIC` با ۳۸ فیلتر IPv4+IPv6 و اصلاح `FWP_V4_ADDR_MASK = 0x100` و `FWP_V6_ADDR_MASK = 0x101`) محدود به حالت **Wintun TUN** (غیرفعال در System Proxy و پاک‌سازی خودکار توسط هسته ویندوز در کرش).
  - بررسی زنده و قابل‌لغو IP و موقعیت خروجی فقط از داخل تونل فعال (`—` در قطع اتصال).
  - ذخیره‌سازی اتمیک `usage_history.json` (۹۰ روز آمار روزانه و ۵۰ نشست اخیر) همراه با کارت‌های KPI، نمودار میله‌ای ۷ روزه SVG، جدول نشست‌های اخیر و دکمه Clear History در Diagnostics.

> **یادداشت‌ها:**
> - **آیکون `.syso` در ARM64:** باینری‌های `windows/arm64` با `wintun_arm64.dll` و `WebView2Loader.dll` منطبق ساخته شده‌اند ولی به‌دلیل نبود ابزار کامپایل `.syso` برای ARM64 روی سیستم بیلد، بدون آیکون داخلی `.syso` هستند.
> - **تست WFP واقعی:** تایید مسدودسازی واقعی بسته‌ها در هسته ویندوز باید به‌صورت دستی در ماشین مجازی ایزوله Windows (با دسترسی Administrator) انجام شود.

</div>
