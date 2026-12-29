# FYRNOX v1.3.1 — Release Notes

[English](#english) | [فارسی](#persian)

---

<a id="english"></a>

## English

**FYRNOX v1.3.1** is a focused reliability and UX patch release addressing Issue [#30](https://github.com/yousefkiamozafari/FYRNOX/issues/30). Zero new external Go dependencies; 100% pure-Go `CGO_ENABLED=0` across `windows/amd64`, `windows/arm64`, and `windows/386`.

### What's New in v1.3.1
- **Safe In-Place Installer Upgrade ([#30](https://github.com/yousefkiamozafari/FYRNOX/issues/30)):**
  - Replaced forced `taskkill /F` with a pure-Go Win32 named shutdown event handshake (`Local\FYRNOX_GracefulShutdown`) that triggers full `gracefulShutdown()` (tearing down System Proxy, Wintun TUN, and dynamic WFP Kill Switch even when `minimize_to_tray` is enabled).
  - Checks exclusive file locks across `Fyrnox.exe`, `Uninstall.exe`, and `wintun.dll` (8s bounded wait) with a safe `Retry / Cancel` fallback prompt for older running versions (exit code `2` in `-silent` mode) — never force-kills and never overwrites partially.
  - Stages every payload binary to a sibling `.tmp.<pid>` file (`Sync()` + `Close()`) before swapping them into place, while keeping the stable `HKCU\...\Uninstall\Fyrnox` key, user data/settings/tokens/history, and any existing `Start with Windows` (`HKCU\...\Run\Fyrnox`, preserving `--minimized`) intact.
- **Refined Settings `Check for Update` → Project README Redirect ([#30](https://github.com/yousefkiamozafari/FYRNOX/issues/30)):**
  - Placed the single **`Check for Update`** button and inline status text directly in **System Tray, Startup & Updates** alongside `Auto-check for Updates`.
  - When a newer version is available, both Settings and the top notification banner display an explicit **`Open Project README`** button linking directly to `https://github.com/yousefkiamozafari/FYRNOX#readme`.
  - Hardened `isAllowedReleaseURL()` with strict `net/url.Parse` checks (`https`, exact `github.com`, `User == nil`, `RawQuery == ""`, no `\`/`..`, exact README with `#readme`/`#english`/`#persian` or `/releases/...`) and preserved live update status across EN↔FA language toggles via `textContent`.

### Release Assets (`v1.3.1`)
- `FYRNOX-v1.3.1-windows-amd64-portable.zip` / `FYRNOX-v1.3.1-windows-amd64-setup.exe` (`0x8664`)
- `FYRNOX-v1.3.1-windows-arm64-portable.zip` / `FYRNOX-v1.3.1-windows-arm64-setup.exe` (`0xAA64`)
- `FYRNOX-v1.3.1-windows-386-portable.zip` / `FYRNOX-v1.3.1-windows-386-setup.exe` (`0x014C`)
- `SHA256SUMS.txt`

> **Upgrade Note:**
> - **From `v1.3.0` to `v1.3.1`:** If `v1.3.0` is still running when you launch the `v1.3.1` installer, Setup displays a safe **`Retry / Cancel`** prompt once asking you to exit FYRNOX from the window or System Tray (because `v1.3.0` predates `Local\FYRNOX_GracefulShutdown`). Upgrades from **`v1.3.1+` onward** shut down automatically and cleanly.
> - **ARM64 `.syso` Icon:** `windows/arm64` binaries ship with matched `wintun_arm64.dll` (`0xAA64`) and embedded `WebView2Loader.dll` without an embedded `.syso` icon resource (no ARM64 windres/rsrc compiler available on the release host).

---

<a id="persian"></a>

<div dir="rtl" align="right">

## فارسی

نسخه **FYRNOX v1.3.1** یک به‌روزرسانی اصلاحی متمرکز روی پایداری ارتقا و تجربه کاربری بررسی به‌روزرسانی (Issue [#30](https://github.com/yousefkiamozafari/FYRNOX/issues/30)) است. بدون هیچ وابستگی خارجی جدید و با پشتیبانی کامل `CGO_ENABLED=0` در هر سه معماری `windows/amd64`، `windows/arm64` و `windows/386`.

### تغییرات نسخه v1.3.1
- **ارتقای امن درجا در نصاب ([#30](https://github.com/yousefkiamozafari/FYRNOX/issues/30)):**
  - حذف کامل `taskkill /F` و جایگزینی با رویداد نام‌دار Win32 (`Local\FYRNOX_GracefulShutdown`) که خروج تمیز (`gracefulShutdown` شامل پاک‌سازی پروکسی، Wintun TUN و WFP Kill Switch حتی با فعال بودن `minimize_to_tray`) را اجرا می‌کند.
  - بررسی قفل انحصاری فایل‌ها تا ۸ ثانیه با پیام امن `Retry / Cancel` برای نسخه‌های قدیمی‌تر (کد خروج `2` در حالت `-silent`) — بدون بستن اجباری یا بازنویسی ناقص.
  - استیج کردن تمام فایل‌های باینری در فایل موقت (`.tmp.<pid>` + `Sync()`) پیش از جایگزینی، با حفظ کلید ثابت `HKCU\...\Uninstall\Fyrnox`، تمام تنظیمات/توکن‌ها/تاریخچه کاربر و حفظ مسیر `HKCU\...\Run\Fyrnox` (همراه با `--minimized`).
- **بهبود `Check for Update` در تنظیمات و هدایت به صفحه README ([#30](https://github.com/yousefkiamozafari/FYRNOX/issues/30)):**
  - انتقال دکمه واحد **بررسی به‌روزرسانی (`Check for Update`)** و وضعیت خطی آن به بخش **System Tray, Startup & Updates** در کنار کلید بررسی خودکار.
  - نمایش دکمه صریح **ورود به صفحه README پروژه (`Open Project README`)** با لینک مستقیم `https://github.com/yousefkiamozafari/FYRNOX#readme` در تنظیمات و بنر بالای برنامه هنگام انتشار نسخه جدید.
  - سخت‌سازی `isAllowedReleaseURL()` با `net/url.Parse` و حفظ پیام زنده وضعیت آپدیت هنگام جابه‌جایی زبان EN↔FA.

### یادداشت مهم ارتقا
- **ارتقا از `v1.3.0` به `v1.3.1`:** اگر هنگام اجرای نصاب `v1.3.1` نسخه `v1.3.0` در حال اجرا باشد، یک‌بار پیام امن **`Retry / Cancel`** نمایش داده می‌شود تا برنامه را از پنجره یا سینی سیستم ببندید (زیرا `v1.3.0` فاقد رویداد نام‌دار `Local\FYRNOX_GracefulShutdown` است). از نسخه **`v1.3.1+`** به بعد، فرآیند بستن و ارتقا کاملاً خودکار و تمیز انجام می‌شود.
- **آیکون `.syso` در ARM64:** باینری‌های `windows/arm64` با `wintun_arm64.dll` و `WebView2Loader.dll` منطبق ساخته شده‌اند ولی به‌دلیل نبود ابزار کامپایل `.syso` برای ARM64 روی سیستم بیلد، بدون آیکون داخلی `.syso` هستند.

</div>
