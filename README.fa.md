# Rango 🦎

**یک Local Mirror برای رجیستری پکیج‌ها، مخصوص کار در شرایط بدون اینترنت — با زبان Go.**

[![Go](https://img.shields.io/badge/Go-1.23+-00ADD8?logo=go)](./go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](./LICENSE)
[![English docs](https://img.shields.io/badge/docs-English-blue)](./README.md)

رنگو یک ماشین (سرور لوکال یا سیستم خودتان) را به **آینه محلی** رجیستری‌های پکیج تبدیل می‌کند.
کافی است پکیج‌منیجرها را به آن نشانه ببرید:

- **وقتی اینترنت هست** — همه درخواست‌ها به‌صورت شفاف پروکسی و روی دیسک کش می‌شوند.
- **وقتی اینترنت قطع می‌شود** — رنگو همچنان از کش جواب می‌دهد: متادیتا به‌صورت stale
  سرو می‌شود و آرتیفکت‌ها (tarball و wheel و jar و crate و…) برای همیشه کش شده‌اند.
- **قبل از قطعیِ برنامه‌ریزی‌شده یا سفر** — دستور `rango prefetch` لاک‌فایل‌های پروژه را
  می‌خواند و هر چیزی که لازم است را از قبل دانلود می‌کند تا نصب‌ها بدون اینترنت هم کار کنند.

```bash
# ۱. اجرای میرور
rango serve

# ۲. نشاندن پکیج‌منیجر به آن (فقط یک بار)
npm config set registry http://127.0.0.1:8080/npm/

# ۳. قبل از قطع اینترنت، پر کردن کش از روی لاک‌فایل‌ها
rango prefetch .

# ۴. اینترنت را قطع کنید؛ نصب ادامه دارد
npm install      # کار می‌کند — از کش لوکال سرو می‌شود
```

مستندات کامل انگلیسی (پیش‌فرض پروژه) در [README.md](./README.md) و راهنمای دقیق
هر پکیج‌منیجر در [docs/REGISTRIES.md](./docs/REGISTRIES.md) قرار دارد.

---

## رجیستری‌های پشتیبانی‌شده

| اکوسیستم | رجیستری | مسیر لوکال | پکیج‌منیجرها | وضعیت |
|---|---|---|---|---|
| JavaScript | npm Registry | `/npm` | npm، yarn، pnpm | ✅ |
| Python | PyPI | `/pypi` | pip، uv، pipenv | ✅ |
| Go | Go Modules | `/go` | go mod | ✅ |
| Rust | crates.io | `/cargo` | cargo | ✅ |
| Java / Kotlin | Maven Central | `/maven` | maven، gradle، kotlin | ✅ |
| Ruby | RubyGems | `/gems` | gem، bundler | ✅ |
| .NET | NuGet Gallery | `/nuget` | dotnet، nuget، paket | ✅ |
| PHP | Packagist | `/packagist` | composer | ✅ |
| R | CRAN | `/cran` | install.packages | ✅ |
| Perl | CPAN | `/cpan` | cpan، cpanm | ✅ |
| Dart / Flutter | pub.dev | `/pub` | pub، flutter | ✅ |
| C/C++ و Swift | Conan، SwiftPM، vcpkg | — | — | 🚧 در نقشه راه |

## نحوه کار

رنگو یک **پروکسی کش‌کننده (Pull-Through Cache)** با بازنویسی پاسخ‌هاست:

1. **مسیریابی** — هر رجیستری به‌صورت دیتا تعریف شده: مجموعه‌ای از Route ها که
   پیشوند URL لوکال را به آدرس آپ‌استریم نگاشت می‌کند.
2. **دسته‌بندی** — هر درخواست یا *متادیتا* است (با TTL، آنلاین رفرش می‌شود) یا
   *آرتیفکت* (immutable و کش همیشگی).
3. **بازنویسی** — URLهای مطلق داخل متادیتا (لینک tarball در npm، لینک فایل‌ها در
   PyPI، service index در NuGet، zipball های گیت‌هاب در Packagist و…) به آدرس لوکال
   بازنویسی و **به همان شکل بازنویسی‌شده کش می‌شوند** تا سرو در حالت آفلاین دقیق باشد.
4. **Fallback** — اگر آپ‌استریم در دسترس نباشد، متادیتای کش‌شده stale سرو می‌شود.
   در حالت `--offline` هیچ تماسی با اینترنت برقرار نمی‌شود.
5. **Prefetch** — `rango prefetch` یک میرور داخلی بالا می‌آورد و همان درخواست‌هایی را
    که پکیج‌منیجر واقعی می‌فرستد برای تک‌تک وابستگی‌های لاک‌فایل‌ها ارسال می‌کند.

## نصب

**از سورس** (Go 1.23 به بالا):

```bash
git clone https://github.com/ArefShojaei/rango
cd rango
make build          # خروجی: ./bin/rango
```

هیچ کانفیگ زمانِ بیلد لازم نیست — همه‌چیز در زمان اجرا با فایل YAML یا فلگ‌های CLI
تنظیم می‌شود.

## شروع سریع

```bash
rango serve                                  # میرور روی 127.0.0.1:8080

# در ترمینال دیگر — تنظیم پکیج‌منیجرها
npm config set registry http://127.0.0.1:8080/npm/
pip config set global.index-url http://127.0.0.1:8080/pypi/simple/
go env -w GOPROXY=http://127.0.0.1:8080/go,direct

rango status                                 # آمار کش
```

دستور `rango config <registry>` تنظیمات آمادهٔ هر پکیج‌منیجر را چاپ می‌کند؛
مثلاً `rango config pip` یا `rango config cargo`.

### آماده‌سازی برای کار آفلاین

```bash
rango prefetch .                          # اسکن بازگشتی لاک‌فایل‌ها در دایرکتوری جاری
rango prefetch package-lock.json go.sum   # فایل‌های خاص

# میرور کردن یک پکیج تکی بدون لاک‌فایل
rango add npm lodash@4.17.21
rango add pypi requests==2.31.0
rango add maven org.apache.commons:commons-lang3:3.14.0

# وقتی اینترنت قطع شد (یا برای اجبار به کش)
rango serve --offline
```

| ابزار | لاک‌فایل | نکته |
|---|---|---|
| npm | `package-lock.json` | نسخه‌های v1 تا v3 |
| yarn | `yarn.lock` | فرمت v1 |
| pip | `requirements.txt` | وابستگی‌های transitively هم باید pin باشند (پایین را ببینید) |
| go | `go.sum` | برای هر ماژول `.info`/`.mod`/`.zip` + `@v/list` |
| cargo | `Cargo.lock` | فقط وابستگی‌های رجیستری |
| bundler | `Gemfile.lock` | specs بخش GEM |
| composer | `composer.lock` | متادیتا + آرشیو dist گیت‌هاب |
| nuget | `packages.lock.json` | حالت lock دات‌نت |

> **نکته pip:** فایل `requirements.txt` به‌تنهایی وابستگی‌های transitively را pin نمی‌کند.
> برای نصب کامل آفلاین، فایل را با `pip freeze > requirements.txt` بسازید یا از
> `pip-compile` استفاده کنید و بعد `rango prefetch` بزنید.

## مرجع دستورها

| دستور | کار |
|---|---|
| `rango serve` | اجرای میرور (`--host`، `--port`، `--offline`، `--cache-dir`) |
| `rango prefetch <مسیرها>` | پر کردن کش از لاک‌فایل‌ها (میرور داخلی؛ لازم نیست سرور بالا باشد) |
| `rango add <registry> <spec>` | میرور یک پکیج تکی، مثل `rango add cargo serde` |
| `rango config [registry]` | چاپ تنظیمات سمت کلاینت |
| `rango list` | فهرست رجیستری‌ها و مسیرها |
| `rango status` | آمار کش به تفکیک رجیستری |
| `rango clean --registry npm --yes` | پاک کردن کش یک رجیستری (`--all` برای همه) |
| `rango version` | نسخه |

## کانفیگ

رنگو به این ترتیب دنبال فایل کانفیگ می‌گردد: `./rango.yaml` سپس
`~/.config/rango/config.yaml` و در غیر این صورت از مقادیر پیش‌فرض استفاده می‌کند.
نمونهٔ کاملاً کامنت‌گذاری‌شده: [rango.example.yaml](./rango.example.yaml).

نکته‌ها:

- **`server.public_url`** — URLهای بازنویسی‌شده با آدرسی که کلاینت‌ها استفاده می‌کنند
  کش می‌شوند. اگر رنگو تحت آدرس ثابتی در دسترس است (مثلاً میرور شبکه لوکال) آن را
  تنظیم کنید؛ در غیر این صورت از هدر `Host` درخواست استفاده می‌شود.
- **Overriding آپ‌استریم** — می‌توانید رنگو را پشت یک میرور دیگر (مثلاً میرور
  داخل کشور) قرار دهید و همچنان یک کش لوکال یکپارچه داشته باشید.
- **محدودیت نرخ آپ‌استریم** (مثل خطای 429 در Maven Central) به‌صورت شفاف رله می‌شود —
  دلیلی دیگر برای یک‌بار گرم کردن کش و سرو کردن همه‌چیز لوکال.

## سرو برای تیم / شبکه

```bash
rango serve --host 0.0.0.0 --port 8080
```

سپس همه سیستم‌های شبکه ابزارهایشان را به `http://<host>:8080` نشانه ببرند و
`public_url: http://<host>:8080` را در `rango.yaml` تنظیم کنید.

## توسعه

```bash
make test     # تست‌های واحد
make build    # ./bin/rango
```

ساختار پروژه و تصمیم‌های طراحی در [docs/ARCHITECTURE.md](./docs/ARCHITECTURE.md)
مستند شده است. افزودن رجیستری جدید حدوداً ۶۰ خط داده است — راهنمای کامل در همان فایل.

## نقشه راه

- [ ] Swift Package Manager (registry API v1)
- [ ] Conan v2 remote
- [ ] کش نوشتنی vcpkg (پروتکل NuGet)
- [ ] پارس Yarn Berry lock
- [ ] متادیتای Prometheus
- [ ] دی‌داپلیکیشن content-addressed بین رجیستری‌ها

## لایسنس

[MIT](./LICENSE) © ArefShojaei
