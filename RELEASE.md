# FYRNOX v1.2.0 — Release Notes

[English](#english) | [فارسی](#persian)

---

<a id="english"></a>

## English

**FYRNOX v1.2.0** introduces an isolated embedded **Browser Sign-In** fallback for Firefox Accounts, a narrowly scoped loopback `SignInProxy`, structured authentication error classification, native **Windows ARM64** build & installer support, and UI/telemetry/installer polish from our full pre-release audit.

### Key Changes in v1.2.0
- **Browser Sign-In Fallback (`-browser-signin`):** Launches an isolated WebView2 subprocess with an ephemeral `DataPath` and scoped loopback CONNECT proxy (`127.0.0.1:0`, HTTPS `:443` allowlist only) to handle Mozilla CAPTCHA, email confirmation, TOTP, and federated sign-in without modifying system-wide WinINet settings.
- **Auth Error Classification & Fastly Alignment:** Unified `FirefoxUserAgent()` and `Accept-Encoding: identity` across challenge requests, OAuth PKCE (`S256`) fallback on HTTP 406, typed `AuthError` responses, secret redaction (`RedactAuthSecrets`), and fast-fail on rejected session verification.
- **Multi-Architecture Windows Support:** Added **`windows/arm64`** Portable (`.zip`) and Setup (`.exe`) packages alongside **`amd64`** and **`386`**, each paired with PE-verified matching `wintun.dll` and `WebView2Loader.dll`. *(Note: ARM64 binaries compile without an embedded `.syso` icon resource because no ARM64 windres/rsrc compiler was available locally.)*
- **UI, Globe & Installer Fixes:**
  - Removed all remaining hardcoded `42 ms` latency fallbacks and fake initial quota values (`8.7 / 50.0 GB`).
  - Fixed `globe.js` exit badge selector (`#globe-exit-badge` → `#floating-exit-badge`).
  - Wired bottom-left `#user-email-label` to real account status, fixed overlap with `#main-nav-dock`, contained telemetry sparklines inside cards, and added scroll clearance under the floating dock.
  - Installer (`cmd/installer/main.go`) now validates file writes, escapes PowerShell shortcut paths, includes `wintun.dll` in `EstimatedSize`, and checks WebView2 Runtime presence.
  - Uninstaller (`cmd/uninstaller/main.go`) only clears WinINet proxy when pointing to FYRNOX's local ports (`20808/20809`).
- **Repository Hygiene:** Removed hardcoded user-profile paths from helper scripts and ignored `dist/` and stray `folderico-*.ico` files.

### Release Assets (`v1.2.0`)
- `FYRNOX-v1.2.0-windows-amd64-portable.zip` / `FYRNOX-v1.2.0-windows-amd64-setup.exe` (`0x8664`)
- `FYRNOX-v1.2.0-windows-arm64-portable.zip` / `FYRNOX-v1.2.0-windows-arm64-setup.exe` (`0xAA64`)
- `FYRNOX-v1.2.0-windows-386-portable.zip` / `FYRNOX-v1.2.0-windows-386-setup.exe` (`0x014C`)
- `SHA256SUMS.txt`

> **Verification Note:** Native Windows BFE packet-capture validation for WFP IPv6 leak prevention and live end-to-end Browser Sign-In against a real Firefox Account remain separate manual acceptance gates.

---

<a id="persian"></a>

<div dir="rtl" align="right">

## فارسی

نسخه **FYRNOX v1.2.0** قابلیت **ورود با مرورگر (Browser Sign-In)** در محیط ایزوله WebView2، پروکسی محلی بسیار محدود `SignInProxy`، دسته‌بندی ساخت‌یافته خطاهای احراز هویت، بسته‌های بومی **Windows ARM64** و مجموعه‌ای از اصلاحات دقیق رابط کاربری، نصاب و پاک‌سازی مخزن را ارائه می‌دهد.

### مهم‌ترین تغییرات نسخه v1.2.0
- **ورود با مرورگر (Browser Sign-In):** اجرای پنجره ایزوله WebView2 با پروفایل موقت و پروکسی محدود `127.0.0.1:0` (صرفاً `CONNECT :443` برای دامنه‌های مجاز موزیلا/فایرفاکس) جهت عبور از چالش CAPTCHA و تایید ایمیل/TOTP بدون تغییر تنظیمات پروکسی سیستم.
- **بهبود مسیر احراز هویت مستقیم و Fastly:** یکپارچه‌سازی `FirefoxUserAgent()` و `Accept-Encoding: identity`، مسیر جایگزین OAuth PKCE (`S256`) در خطای `HTTP 406`، حذف اطلاعات حساس از لاگ‌ها و دسته‌بندی دقیق خطاها.
- **پشتیبانی از هر سه معماری ویندوز:** افزودن بسته‌های **Portable** و **Setup** برای **`windows/arm64`** در کنار **`amd64`** و **`386`** با درایورهای منطبق `wintun.dll` و `WebView2Loader.dll`. *(یادداشت: فایل اجرایی ARM64 به‌دلیل نبود ابزار تولید `.syso` برای ARM64 روی سیستم بیلد، بدون آیکون داخلی `.syso` کامپایل شده است.)*
- **اصلاحات رابط کاربری، کره سه‌بعدی و نصاب:**
  - حذف مقادیر ثابت `42 ms` و سهمیه پیش‌فرض جعلی `8.7 / 50.0 GB` از HTML/JS.
  - اصلاح شناسه باج خروجی در `globe.js` (`#floating-exit-badge`).
  - اتصال `#user-email-label` به حساب واقعی، رفع هم‌پوشانی با داک ناوبری، جاگذاری دقیق نمودارهای اسپارک‌لاین داخل کارت‌ها و افزودن فاصله اسکرول پایین صفحات.
  - بررسی خطای نوشتن فایل‌ها، escaping امن مسیرهای PowerShell، محاسبه دقیق `EstimatedSize` و بررسی وجود WebView2 Runtime در نصاب.
  - پاک‌سازی ایمن پروکسی سیستم در `Uninstall.exe` تنها در صورت اشاره به پورت‌های محلی FYRNOX (`20808/20809`).

</div>
