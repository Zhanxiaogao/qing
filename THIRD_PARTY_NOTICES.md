# Third-Party Notices

**qing** is licensed under the [MIT License](LICENSE). This project embeds or depends on the following third-party open-source components, each governed by its own license terms.

---

## 1. Bundled / Embedded Frontend & UI Assets

### Google Material Symbols (Outlined)
- **Usage**: Application UI icons (`assets/icons/*.svg`, compiled into `src/core/internal/uisrv/web/icons/sprite.svg`).
- **License**: Apache License 2.0
- **Source**: https://github.com/google/material-design-icons
- **Full license text**: See [assets/icons/LICENSE-Material-Symbols.txt](assets/icons/LICENSE-Material-Symbols.txt).

### CodeMirror 6
- **Usage**: Code and payload editor (`src/core/internal/uisrv/editor.bundle.js`, global `window.QCM`).
- **Copyright**: Copyright (C) 2018-2025 by Marijn Haverbeke <marijn@haverbeke.berlin> and others
- **License**: MIT License
- **Source**: https://codemirror.net/
- **Rebuild Notes**: Bundled via `esbuild --bundle --minify --format=iife` from official `@codemirror/{state,view,commands,language,search,autocomplete,lint,lang-json,lang-xml,lang-html,lang-css,lang-javascript,lang-python}` and `@lezer/highlight` packages, exposing the minimal editor API on `window.QCM`.

```text
MIT License

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
```

### highlight.js (v11.9.0)
- **Usage**: Syntax highlighting (`src/core/internal/uisrv/hljs.bundle.js` and syntax theme tables).
- **Copyright**: Copyright (c) 2006, Ivan Sagalaev and highlight.js contributors
- **License**: BSD 3-Clause License
- **Source**: https://highlightjs.org/
- **Rebuild Notes**: Standard `highlight.js@11.9.0` browser core bundle with built-in common languages plus `http` and `protobuf` grammars.

```text
BSD 3-Clause License

Copyright (c) 2006, Ivan Sagalaev.
All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

* Redistributions of source code must retain the above copyright notice, this
  list of conditions and the following disclaimer.

* Redistributions in binary form must reproduce the above copyright notice,
  this list of conditions and the following disclaimer in the documentation
  and/or other materials provided with the distribution.

* Neither the name of the copyright holder nor the names of its
  contributors may be used to endorse or promote products derived from
  this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### qrcode-generator
- **Usage**: QR code generation for LAN pairing and certificate download (`src/core/internal/uisrv/qrcode.min.js` and `frontend/`).
- **Copyright**: Copyright (c) 2009 Kazuhiko Arase
- **License**: MIT License
- **Source**: https://github.com/kazuhikoarase/qrcode-generator

```text
MIT License

Copyright (c) 2009 Kazuhiko Arase

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

---

## 2. Vendored Native / C++ Dependencies (`src/third_party/`)

### webview / webview_go (Patched Copy)
- **Path**: `src/third_party/webview_go/`
- **Copyright**: Copyright (c) 2017 Serge Zaitsev; Copyright (c) 2020 webview; Copyright (c) 2022 Steffen André Langnes
- **License**: MIT License
- **Full license text**: [src/third_party/webview_go/LICENSE](src/third_party/webview_go/LICENSE), [src/third_party/webview_go/libs/webview/LICENSE](src/third_party/webview_go/libs/webview/LICENSE)

### Microsoft WebView2 SDK Headers
- **Path**: `src/third_party/webview_go/libs/mswebview2/`
- **Copyright**: Copyright (C) Microsoft Corporation. All rights reserved.
- **License**: Microsoft WebView2 Redistributable License (BSD-style)
- **Full license text**: [src/third_party/webview_go/libs/mswebview2/LICENSE](src/third_party/webview_go/libs/mswebview2/LICENSE)

### Qing Cert Magisk Module (First-Party Asset)
- **Path**: `mobile/magisk/` (packaged into `mobile/android/app/src/main/assets/qing-cert-magisk-v1.0.0.zip` via `scripts/build-magisk-zip.py`)
- **Copyright**: Copyright (c) 2026 qing
- **License**: MIT License ([mobile/magisk/LICENSE](mobile/magisk/LICENSE))

---

## 3. Complete Direct & Transitive Dependencies

<!-- BEGIN GENERATED DEPENDENCIES -->
Generated from [`src/core/go.mod`](src/core/go.mod), [`frontend/package-lock.json`](frontend/package-lock.json), [`tests/e2e/package-lock.json`](tests/e2e/package-lock.json), and [`mobile/pubspec.lock`](mobile/pubspec.lock) via `python3 scripts/gen-third-party-notices.py`.

### 3.1 Go Modules (`src/core/go.mod`, 167 modules)

| Module | Version | Scope | License |
|---|---|---|---|
| `al.essio.dev/pkg/shellescape` | `v1.5.1` | transitive | See upstream repository |
| `atomicgo.dev/cursor` | `v0.2.0` | transitive | See upstream repository |
| `atomicgo.dev/keyboard` | `v0.2.9` | transitive | See upstream repository |
| `atomicgo.dev/schedule` | `v0.1.0` | transitive | See upstream repository |
| `cloud.google.com/go/compute/metadata` | `v0.3.0` | transitive | See upstream repository |
| `dario.cat/mergo` | `v1.0.2` | transitive | See upstream repository |
| `git.sr.ht/~jackmordaunt/go-toast/v2` | `v2.0.3` | transitive | MIT |
| `github.com/AlekSi/pointer` | `v1.2.0` | transitive | See upstream repository |
| `github.com/BurntSushi/toml` | `v1.6.0` | transitive | See upstream repository |
| `github.com/Ladicle/tabwriter` | `v1.0.0` | transitive | See upstream repository |
| `github.com/Masterminds/goutils` | `v1.1.1` | transitive | See upstream repository |
| `github.com/Masterminds/semver/v3` | `v3.4.0` | transitive | See upstream repository |
| `github.com/Masterminds/sprig/v3` | `v3.3.0` | transitive | See upstream repository |
| `github.com/Microsoft/go-winio` | `v0.6.2` | transitive | See upstream repository |
| `github.com/ProtonMail/go-crypto` | `v1.3.0` | transitive | See upstream repository |
| `github.com/alecthomas/chroma/v2` | `v2.23.1` | transitive | See upstream repository |
| `github.com/andybalholm/brotli` | `v1.1.1` | direct | MIT |
| `github.com/atotto/clipboard` | `v0.1.4` | transitive | See upstream repository |
| `github.com/atterpac/refresh` | `v1.1.4` | transitive | See upstream repository |
| `github.com/aymanbagabas/go-osc52/v2` | `v2.0.1` | transitive | See upstream repository |
| `github.com/aymerick/douceur` | `v0.2.0` | transitive | See upstream repository |
| `github.com/blakesmith/ar` | `v0.0.0-20190502131153-809d4375e1fb` | transitive | See upstream repository |
| `github.com/bufbuild/protocompile` | `v0.14.1` | transitive | Apache-2.0 |
| `github.com/catppuccin/go` | `v0.3.0` | transitive | See upstream repository |
| `github.com/cavaliergopher/cpio` | `v1.0.1` | transitive | See upstream repository |
| `github.com/chainguard-dev/git-urls` | `v1.0.2` | transitive | See upstream repository |
| `github.com/charmbracelet/bubbles` | `v0.21.1-0.20250623103423-23b8fd6302d7` | transitive | See upstream repository |
| `github.com/charmbracelet/bubbletea` | `v1.3.10` | transitive | See upstream repository |
| `github.com/charmbracelet/colorprofile` | `v0.4.1` | transitive | See upstream repository |
| `github.com/charmbracelet/glamour` | `v0.10.0` | transitive | See upstream repository |
| `github.com/charmbracelet/huh` | `v0.8.0` | transitive | See upstream repository |
| `github.com/charmbracelet/lipgloss` | `v1.1.1-0.20250404203927-76690c660834` | transitive | See upstream repository |
| `github.com/charmbracelet/x/ansi` | `v0.11.4` | transitive | See upstream repository |
| `github.com/charmbracelet/x/cellbuf` | `v0.0.14` | transitive | See upstream repository |
| `github.com/charmbracelet/x/exp/slice` | `v0.0.0-20260122224438-b01af16209d9` | transitive | See upstream repository |
| `github.com/charmbracelet/x/exp/strings` | `v0.0.0-20260122224438-b01af16209d9` | transitive | See upstream repository |
| `github.com/charmbracelet/x/term` | `v0.2.2` | transitive | See upstream repository |
| `github.com/clipperhouse/displaywidth` | `v0.7.0` | transitive | See upstream repository |
| `github.com/clipperhouse/stringish` | `v0.1.1` | transitive | See upstream repository |
| `github.com/clipperhouse/uax29/v2` | `v2.4.0` | transitive | See upstream repository |
| `github.com/cloudflare/circl` | `v1.6.3` | transitive | See upstream repository |
| `github.com/coder/websocket` | `v1.8.14` | transitive | See upstream repository |
| `github.com/containerd/console` | `v1.0.5` | transitive | See upstream repository |
| `github.com/cyphar/filepath-securejoin` | `v0.6.1` | transitive | See upstream repository |
| `github.com/danieljoos/wincred` | `v1.2.3` | transitive | See upstream repository |
| `github.com/davecgh/go-spew` | `v1.1.1` | transitive | See upstream repository |
| `github.com/dlclark/regexp2` | `v1.11.5` | transitive | See upstream repository |
| `github.com/dominikbraun/graph` | `v0.23.0` | transitive | See upstream repository |
| `github.com/dustin/go-humanize` | `v1.0.1` | transitive | See upstream repository |
| `github.com/ebitengine/purego` | `v0.11.1` | transitive | Apache-2.0 |
| `github.com/emirpasic/gods` | `v1.18.1` | transitive | See upstream repository |
| `github.com/erikgeiser/coninput` | `v0.0.0-20211004153227-1c3628e74d0f` | transitive | See upstream repository |
| `github.com/fatih/color` | `v1.18.0` | transitive | See upstream repository |
| `github.com/fsnotify/fsnotify` | `v1.9.0` | transitive | BSD-3-Clause |
| `github.com/fxamacker/cbor/v2` | `v2.10.0` | transitive | MIT |
| `github.com/go-git/gcfg` | `v1.5.1-0.20230307220236-3a3c6141e376` | transitive | See upstream repository |
| `github.com/go-git/go-billy/v5` | `v5.9.0` | transitive | See upstream repository |
| `github.com/go-git/go-git/v5` | `v5.19.2` | transitive | See upstream repository |
| `github.com/go-ole/go-ole` | `v1.3.0` | transitive | See upstream repository |
| `github.com/go-task/slim-sprig/v3` | `v3.0.0` | transitive | See upstream repository |
| `github.com/go-task/template` | `v0.2.0` | transitive | See upstream repository |
| `github.com/gobwas/glob` | `v0.2.3` | transitive | See upstream repository |
| `github.com/godbus/dbus/v5` | `v5.2.2` | transitive | See upstream repository |
| `github.com/golang-jwt/jwt/v5` | `v5.3.1` | transitive | MIT |
| `github.com/golang/groupcache` | `v0.0.0-20241129210726-2c02b8208cf8` | transitive | See upstream repository |
| `github.com/golang/protobuf` | `v1.5.0` | transitive | See upstream repository |
| `github.com/google/btree` | `v1.1.2` | transitive | Apache-2.0 |
| `github.com/google/go-cmp` | `v0.7.0` | transitive | BSD-3-Clause |
| `github.com/google/jsonschema-go` | `v0.4.3` | transitive | MIT |
| `github.com/google/rpmpack` | `v0.7.1` | transitive | See upstream repository |
| `github.com/google/shlex` | `v0.0.0-20191202100458-e7afc7fbc510` | transitive | See upstream repository |
| `github.com/google/uuid` | `v1.6.0` | transitive | See upstream repository |
| `github.com/gookit/color` | `v1.6.0` | transitive | See upstream repository |
| `github.com/goreleaser/chglog` | `v0.7.4` | transitive | See upstream repository |
| `github.com/goreleaser/fileglob` | `v1.4.0` | transitive | See upstream repository |
| `github.com/goreleaser/nfpm/v2` | `v2.44.1` | transitive | See upstream repository |
| `github.com/gorilla/css` | `v1.0.1` | transitive | See upstream repository |
| `github.com/huandu/xstrings` | `v1.5.0` | transitive | See upstream repository |
| `github.com/jbenet/go-context` | `v0.0.0-20150711004518-d14ea06fba99` | transitive | See upstream repository |
| `github.com/joho/godotenv` | `v1.5.1` | transitive | See upstream repository |
| `github.com/jordanlewis/gcassert` | `v0.0.0-20250430164644-389ef753e22e` | transitive | See upstream repository |
| `github.com/kevinburke/ssh_config` | `v1.4.0` | transitive | See upstream repository |
| `github.com/klauspost/compress` | `v1.18.7` | transitive | Apache-2.0 |
| `github.com/klauspost/cpuid/v2` | `v2.3.0` | transitive | See upstream repository |
| `github.com/klauspost/pgzip` | `v1.2.6` | transitive | See upstream repository |
| `github.com/leaanthony/clir` | `v1.7.0` | transitive | See upstream repository |
| `github.com/leaanthony/dmg` | `v0.0.0-20260731074841-5c28840cf819` | transitive | See upstream repository |
| `github.com/lithammer/fuzzysearch` | `v1.1.8` | transitive | See upstream repository |
| `github.com/lmittmann/tint` | `v1.1.3` | transitive | See upstream repository |
| `github.com/lucasb-eyer/go-colorful` | `v1.3.0` | transitive | See upstream repository |
| `github.com/mattn/go-colorable` | `v0.1.14` | transitive | See upstream repository |
| `github.com/mattn/go-isatty` | `v0.0.20` | transitive | See upstream repository |
| `github.com/mattn/go-localereader` | `v0.0.1` | transitive | See upstream repository |
| `github.com/mattn/go-runewidth` | `v0.0.19` | transitive | See upstream repository |
| `github.com/mattn/go-zglob` | `v0.0.6` | transitive | See upstream repository |
| `github.com/metacubex/gvisor` | `v0.0.0-20260922041103-e2cbcd6e7400` | transitive | Apache-2.0 |
| `github.com/microcosm-cc/bluemonday` | `v1.0.27` | transitive | See upstream repository |
| `github.com/mitchellh/copystructure` | `v1.2.0` | transitive | See upstream repository |
| `github.com/mitchellh/hashstructure/v2` | `v2.0.2` | transitive | See upstream repository |
| `github.com/mitchellh/reflectwalk` | `v1.0.2` | transitive | See upstream repository |
| `github.com/modelcontextprotocol/go-sdk` | `v1.8.0` | direct | Apache-2.0 |
| `github.com/muesli/ansi` | `v0.0.0-20230316100256-276c6243b2f6` | transitive | See upstream repository |
| `github.com/muesli/cancelreader` | `v0.2.2` | transitive | See upstream repository |
| `github.com/muesli/reflow` | `v0.3.0` | transitive | See upstream repository |
| `github.com/muesli/termenv` | `v0.16.0` | transitive | See upstream repository |
| `github.com/ncruces/go-strftime` | `v1.0.0` | transitive | See upstream repository |
| `github.com/nfnt/resize` | `v0.0.0-20180221191011-83c6a9932646` | transitive | See upstream repository |
| `github.com/pjbgf/sha1cd` | `v0.6.0` | transitive | See upstream repository |
| `github.com/pmezard/go-difflib` | `v1.0.0` | transitive | See upstream repository |
| `github.com/pterm/pterm` | `v0.12.82` | transitive | See upstream repository |
| `github.com/quic-go/go-ossfuzz-seeds` | `v0.1.0` | transitive | See upstream repository |
| `github.com/quic-go/qpack` | `v0.6.0` | transitive | MIT |
| `github.com/quic-go/quic-go` | `v0.66.0` | transitive | MIT |
| `github.com/radovskyb/watcher` | `v1.0.7` | transitive | See upstream repository |
| `github.com/remyoudompheng/bigfft` | `v0.0.0-20230129092748-24d4a6f8daec` | transitive | See upstream repository |
| `github.com/rivo/uniseg` | `v0.4.7` | transitive | See upstream repository |
| `github.com/rjeczalik/notify` | `v0.9.3` | transitive | See upstream repository |
| `github.com/sajari/fuzzy` | `v1.0.0` | transitive | See upstream repository |
| `github.com/segmentio/asm` | `v1.1.3` | transitive | MIT |
| `github.com/segmentio/encoding` | `v0.5.4` | transitive | MIT |
| `github.com/sergi/go-diff` | `v1.4.0` | transitive | See upstream repository |
| `github.com/shopspring/decimal` | `v1.4.0` | transitive | See upstream repository |
| `github.com/skeema/knownhosts` | `v1.3.2` | transitive | See upstream repository |
| `github.com/spf13/cast` | `v1.10.0` | transitive | See upstream repository |
| `github.com/spf13/pflag` | `v1.0.10` | transitive | See upstream repository |
| `github.com/stretchr/testify` | `v1.12.1` | transitive | See upstream repository |
| `github.com/tc-hib/winres` | `v0.3.1` | transitive | See upstream repository |
| `github.com/ulikunitz/xz` | `v0.5.15` | transitive | See upstream repository |
| `github.com/wailsapp/task/v3` | `v3.40.1-patched3` | transitive | See upstream repository |
| `github.com/wailsapp/wails/v3` | `v3.1.0` | direct | MIT |
| `github.com/webview/webview_go` | `v0.0.0-20240831120633-6173450d4dd6 (replaced by ../third_party/webview_go)` | direct | MIT |
| `github.com/x448/float16` | `v0.8.4` | transitive | MIT |
| `github.com/xanzy/ssh-agent` | `v0.3.3` | transitive | See upstream repository |
| `github.com/xo/terminfo` | `v0.0.0-20220910002029-abceb7e1c41e` | transitive | See upstream repository |
| `github.com/xyproto/randomstring` | `v1.0.5` | transitive | See upstream repository |
| `github.com/yosida95/uritemplate/v3` | `v3.0.2` | transitive | BSD-3-Clause |
| `github.com/yuin/goldmark` | `v1.7.17` | transitive | See upstream repository |
| `github.com/yuin/goldmark-emoji` | `v1.0.6` | transitive | See upstream repository |
| `github.com/zalando/go-keyring` | `v0.2.6` | transitive | See upstream repository |
| `github.com/zeebo/xxh3` | `v1.1.0` | transitive | See upstream repository |
| `gitlab.com/digitalxero/go-conventional-commit` | `v1.0.7` | transitive | See upstream repository |
| `go.uber.org/mock` | `v0.5.2` | transitive | See upstream repository |
| `go.yaml.in/yaml/v3` | `v3.0.5` | transitive | See upstream repository |
| `golang.org/x/crypto` | `v0.58.0` | transitive | BSD-3-Clause |
| `golang.org/x/exp` | `v0.0.0-20260410095643-746e56fc9e2f` | transitive | BSD-3-Clause |
| `golang.org/x/image` | `v0.45.0` | transitive | BSD-3-Clause |
| `golang.org/x/mod` | `v0.41.0` | transitive | BSD-3-Clause |
| `golang.org/x/net` | `v0.62.0` | direct | BSD-3-Clause |
| `golang.org/x/oauth2` | `v0.35.0` | transitive | BSD-3-Clause |
| `golang.org/x/sync` | `v0.24.0` | transitive | BSD-3-Clause |
| `golang.org/x/sys` | `v0.49.0` | direct | BSD-3-Clause |
| `golang.org/x/term` | `v0.47.0` | transitive | BSD-3-Clause |
| `golang.org/x/text` | `v0.43.0` | transitive | BSD-3-Clause |
| `golang.org/x/time` | `v0.15.0` | direct | BSD-3-Clause |
| `golang.org/x/tools` | `v0.51.0` | transitive | BSD-3-Clause |
| `golang.zx2c4.com/wintun` | `v0.0.0-20230126152724-0fa3db229ce2` | transitive | MIT |
| `google.golang.org/protobuf` | `v1.36.12` | transitive | BSD-3-Clause |
| `gopkg.in/warnings.v0` | `v0.1.2` | transitive | See upstream repository |
| `gopkg.in/yaml.v2` | `v2.4.0` | transitive | See upstream repository |
| `gopkg.in/yaml.v3` | `v3.0.1` | transitive | See upstream repository |
| `howett.net/plist` | `v1.0.2-0.20250314012144-ee69052608d9` | transitive | See upstream repository |
| `modernc.org/libc` | `v1.67.6` | transitive | See upstream repository |
| `modernc.org/mathutil` | `v1.7.1` | transitive | See upstream repository |
| `modernc.org/memory` | `v1.11.0` | transitive | See upstream repository |
| `modernc.org/sqlite` | `v1.44.3` | transitive | See upstream repository |
| `mvdan.cc/sh/v3` | `v3.12.0` | transitive | See upstream repository |
| `software.sslmate.com/src/go-pkcs12` | `v0.8.0` | transitive | BSD-3-Clause |

### 3.2 Frontend npm Packages (`frontend/package-lock.json`, 212 packages)

| Package | Version | License |
|---|---|---|
| `@esbuild/aix-ppc64` | `0.25.12` | MIT |
| `@esbuild/android-arm` | `0.25.12` | MIT |
| `@esbuild/android-arm64` | `0.25.12` | MIT |
| `@esbuild/android-x64` | `0.25.12` | MIT |
| `@esbuild/darwin-arm64` | `0.25.12` | MIT |
| `@esbuild/darwin-x64` | `0.25.12` | MIT |
| `@esbuild/freebsd-arm64` | `0.25.12` | MIT |
| `@esbuild/freebsd-x64` | `0.25.12` | MIT |
| `@esbuild/linux-arm` | `0.25.12` | MIT |
| `@esbuild/linux-arm64` | `0.25.12` | MIT |
| `@esbuild/linux-ia32` | `0.25.12` | MIT |
| `@esbuild/linux-loong64` | `0.25.12` | MIT |
| `@esbuild/linux-mips64el` | `0.25.12` | MIT |
| `@esbuild/linux-ppc64` | `0.25.12` | MIT |
| `@esbuild/linux-riscv64` | `0.25.12` | MIT |
| `@esbuild/linux-s390x` | `0.25.12` | MIT |
| `@esbuild/linux-x64` | `0.25.12` | MIT |
| `@esbuild/netbsd-arm64` | `0.25.12` | MIT |
| `@esbuild/netbsd-x64` | `0.25.12` | MIT |
| `@esbuild/openbsd-arm64` | `0.25.12` | MIT |
| `@esbuild/openbsd-x64` | `0.25.12` | MIT |
| `@esbuild/openharmony-arm64` | `0.25.12` | MIT |
| `@esbuild/sunos-x64` | `0.25.12` | MIT |
| `@esbuild/win32-arm64` | `0.25.12` | MIT |
| `@esbuild/win32-ia32` | `0.25.12` | MIT |
| `@esbuild/win32-x64` | `0.25.12` | MIT |
| `@eslint-community/eslint-utils` | `4.10.1` | MIT |
| `@eslint-community/regexpp` | `4.12.4` | MIT |
| `@eslint/config-array` | `0.21.2` | Apache-2.0 |
| `@eslint/config-helpers` | `0.4.2` | Apache-2.0 |
| `@eslint/core` | `0.17.0` | Apache-2.0 |
| `@eslint/eslintrc` | `3.3.7` | MIT |
| `@eslint/js` | `9.39.4` | MIT |
| `@eslint/js` | `9.39.5` | MIT |
| `@eslint/object-schema` | `2.1.7` | Apache-2.0 |
| `@eslint/plugin-kit` | `0.4.1` | Apache-2.0 |
| `@humanfs/core` | `0.19.2` | Apache-2.0 |
| `@humanfs/node` | `0.16.8` | Apache-2.0 |
| `@humanfs/types` | `0.15.0` | Apache-2.0 |
| `@humanwhocodes/module-importer` | `1.0.1` | Apache-2.0 |
| `@humanwhocodes/retry` | `0.4.3` | Apache-2.0 |
| `@isaacs/nonrecursive-glob-match` | `1.1.0` | BlueOak-1.0.0 |
| `@jridgewell/gen-mapping` | `0.3.13` | MIT |
| `@jridgewell/remapping` | `2.3.5` | MIT |
| `@jridgewell/resolve-uri` | `3.1.3` | MIT |
| `@jridgewell/sourcemap-codec` | `1.6.0` | MIT |
| `@jridgewell/trace-mapping` | `0.3.31` | MIT |
| `@rollup/rollup-android-arm-eabi` | `4.70.0` | MIT |
| `@rollup/rollup-android-arm64` | `4.70.0` | MIT |
| `@rollup/rollup-android-x64` | `4.70.0` | MIT |
| `@rollup/rollup-darwin-arm64` | `4.70.0` | MIT |
| `@rollup/rollup-darwin-x64` | `4.70.0` | MIT |
| `@rollup/rollup-freebsd-arm64` | `4.70.0` | MIT |
| `@rollup/rollup-freebsd-x64` | `4.70.0` | MIT |
| `@rollup/rollup-linux-arm-gnueabihf` | `4.70.0` | MIT |
| `@rollup/rollup-linux-arm-musleabihf` | `4.70.0` | MIT |
| `@rollup/rollup-linux-arm64-gnu` | `4.70.0` | MIT |
| `@rollup/rollup-linux-arm64-musl` | `4.70.0` | MIT |
| `@rollup/rollup-linux-loong64-gnu` | `4.70.0` | MIT |
| `@rollup/rollup-linux-loong64-musl` | `4.70.0` | MIT |
| `@rollup/rollup-linux-ppc64-gnu` | `4.70.0` | MIT |
| `@rollup/rollup-linux-ppc64-musl` | `4.70.0` | MIT |
| `@rollup/rollup-linux-riscv64-gnu` | `4.70.0` | MIT |
| `@rollup/rollup-linux-riscv64-musl` | `4.70.0` | MIT |
| `@rollup/rollup-linux-s390x-gnu` | `4.70.0` | MIT |
| `@rollup/rollup-linux-x64-gnu` | `4.70.0` | MIT |
| `@rollup/rollup-linux-x64-musl` | `4.70.0` | MIT |
| `@rollup/rollup-openbsd-x64` | `4.70.0` | MIT |
| `@rollup/rollup-openharmony-arm64` | `4.70.0` | MIT |
| `@rollup/rollup-win32-arm64-msvc` | `4.70.0` | MIT |
| `@rollup/rollup-win32-ia32-msvc` | `4.70.0` | MIT |
| `@rollup/rollup-win32-x64-gnu` | `4.70.0` | MIT |
| `@rollup/rollup-win32-x64-msvc` | `4.70.0` | MIT |
| `@sveltejs/acorn-typescript` | `1.0.13` | MIT |
| `@sveltejs/load-config` | `0.2.3` | MIT |
| `@sveltejs/vite-plugin-svelte` | `5.1.1` | MIT |
| `@sveltejs/vite-plugin-svelte-inspector` | `4.0.1` | MIT |
| `@types/estree` | `1.0.11` | MIT |
| `@types/json-schema` | `7.0.15` | MIT |
| `@types/node` | `24.19.4` | MIT |
| `@typescript-eslint/eslint-plugin` | `8.74.0` | MIT |
| `@typescript-eslint/parser` | `8.74.0` | MIT |
| `@typescript-eslint/project-service` | `8.74.0` | MIT |
| `@typescript-eslint/scope-manager` | `8.74.0` | MIT |
| `@typescript-eslint/tsconfig-utils` | `8.74.0` | MIT |
| `@typescript-eslint/type-utils` | `8.74.0` | MIT |
| `@typescript-eslint/types` | `8.74.0` | MIT |
| `@typescript-eslint/typescript-estree` | `8.74.0` | MIT |
| `@typescript-eslint/utils` | `8.74.0` | MIT |
| `@typescript-eslint/visitor-keys` | `8.74.0` | MIT |
| `acorn` | `8.19.0` | MIT |
| `acorn-jsx` | `5.3.2` | MIT |
| `ajv` | `6.15.0` | MIT |
| `ansi-styles` | `4.3.0` | MIT |
| `argparse` | `2.0.1` | Python-2.0 |
| `aria-query` | `5.3.1` | Apache-2.0 |
| `axobject-query` | `4.1.0` | Apache-2.0 |
| `balanced-match` | `1.0.2` | MIT |
| `balanced-match` | `4.0.4` | MIT |
| `brace-expansion` | `1.1.22` | MIT |
| `brace-expansion` | `5.1.2` | MIT |
| `callsites` | `3.1.0` | MIT |
| `chalk` | `4.1.2` | MIT |
| `chokidar` | `4.0.3` | MIT |
| `clsx` | `2.1.1` | MIT |
| `color-convert` | `2.0.1` | MIT |
| `color-name` | `1.1.4` | MIT |
| `concat-map` | `0.0.1` | MIT |
| `cross-spawn` | `7.1.2` | MIT |
| `debug` | `4.4.3` | MIT |
| `deep-is` | `0.1.4` | MIT |
| `deepmerge` | `4.3.1` | MIT |
| `devalue` | `6.0.4` | MIT |
| `esbuild` | `0.25.12` | MIT |
| `escape-string-regexp` | `4.0.0` | MIT |
| `eslint` | `9.39.4` | MIT |
| `eslint-plugin-svelte` | `3.24.1` | MIT |
| `eslint-scope` | `8.4.0` | BSD-2-Clause |
| `eslint-visitor-keys` | `3.4.3` | Apache-2.0 |
| `eslint-visitor-keys` | `4.2.1` | Apache-2.0 |
| `eslint-visitor-keys` | `5.0.1` | Apache-2.0 |
| `esm-env` | `1.2.2` | MIT |
| `espree` | `10.4.0` | BSD-2-Clause |
| `esquery` | `1.7.0` | BSD-3-Clause |
| `esrap` | `2.4.2` | MIT |
| `esrecurse` | `4.3.0` | BSD-2-Clause |
| `estraverse` | `5.3.0` | BSD-2-Clause |
| `esutils` | `2.0.3` | BSD-2-Clause |
| `fast-deep-equal` | `3.1.3` | MIT |
| `fast-json-stable-stringify` | `2.1.0` | MIT |
| `fast-levenshtein` | `2.0.6` | MIT |
| `fdir` | `6.5.0` | MIT |
| `file-entry-cache` | `8.0.0` | MIT |
| `find-up` | `5.0.0` | MIT |
| `flat-cache` | `4.0.1` | MIT |
| `flatted` | `3.6.1` | ISC |
| `fsevents` | `2.3.3` | MIT |
| `glob-parent` | `6.0.2` | ISC |
| `globals` | `14.0.0` | MIT |
| `globals` | `16.5.0` | MIT |
| `has-flag` | `4.0.0` | MIT |
| `ignore` | `5.3.2` | MIT |
| `ignore` | `7.0.17` | MIT |
| `import-fresh` | `3.3.1` | MIT |
| `imurmurhash` | `0.1.4` | MIT |
| `is-extglob` | `2.1.1` | MIT |
| `is-glob` | `4.0.3` | MIT |
| `is-reference` | `3.0.3` | MIT |
| `isexe` | `2.0.0` | ISC |
| `js-yaml` | `4.3.2` | MIT |
| `json-buffer` | `3.0.1` | MIT |
| `json-schema-traverse` | `0.4.1` | MIT |
| `json-stable-stringify-without-jsonify` | `1.0.1` | MIT |
| `keyv` | `4.5.4` | MIT |
| `kleur` | `4.1.5` | MIT |
| `known-css-properties` | `0.37.0` | MIT |
| `levn` | `0.4.1` | MIT |
| `lilconfig` | `2.1.0` | MIT |
| `locate-character` | `3.0.0` | MIT |
| `locate-path` | `6.0.0` | MIT |
| `lodash.merge` | `4.6.2` | MIT |
| `magic-string` | `0.30.21` | MIT |
| `minimatch` | `11.0.10` | BlueOak-1.0.0 |
| `minimatch` | `3.1.5` | ISC |
| `mri` | `1.2.0` | MIT |
| `ms` | `2.1.3` | MIT |
| `nanoid` | `3.3.20` | MIT |
| `natural-compare` | `1.4.0` | MIT |
| `optionator` | `0.9.4` | MIT |
| `p-limit` | `3.1.0` | MIT |
| `p-locate` | `5.0.0` | MIT |
| `parent-module` | `1.0.1` | MIT |
| `path-exists` | `4.0.0` | MIT |
| `path-key` | `3.1.1` | MIT |
| `picocolors` | `1.1.1` | ISC |
| `picomatch` | `4.0.7` | MIT |
| `postcss` | `8.5.34` | MIT |
| `postcss-load-config` | `3.1.4` | MIT |
| `postcss-safe-parser` | `7.1.0` | MIT |
| `postcss-scss` | `4.0.9` | MIT |
| `postcss-selector-parser` | `7.2.1` | MIT |
| `prelude-ls` | `1.2.1` | MIT |
| `punycode` | `2.3.1` | MIT |
| `qrcode-generator` | `1.4.4` | MIT |
| `readdirp` | `4.1.2` | MIT |
| `resolve-from` | `4.0.0` | MIT |
| `rollup` | `4.70.0` | MIT |
| `sade` | `1.8.1` | MIT |
| `semver` | `7.8.6` | ISC |
| `shebang-command` | `2.0.0` | MIT |
| `shebang-regex` | `3.0.0` | MIT |
| `source-map-js` | `1.3.0` | BSD-3-Clause |
| `strip-json-comments` | `3.1.1` | MIT |
| `supports-color` | `7.2.0` | MIT |
| `svelte` | `5.60.2` | MIT |
| `svelte-check` | `4.7.9` | MIT |
| `svelte-eslint-parser` | `1.13.0` | MIT |
| `tinyglobby` | `0.2.17` | MIT |
| `ts-api-utils` | `2.5.0` | MIT |
| `type-check` | `0.4.0` | MIT |
| `typescript` | `5.9.3` | Apache-2.0 |
| `typescript-eslint` | `8.74.0` | MIT |
| `undici-types` | `7.24.6` | MIT |
| `uri-js` | `4.4.1` | BSD-2-Clause |
| `util-deprecate` | `1.0.2` | MIT |
| `vite` | `6.4.6` | MIT |
| `vitefu` | `1.1.4` | MIT |
| `which` | `2.0.2` | ISC |
| `word-wrap` | `1.2.5` | MIT |
| `yaml` | `1.10.3` | ISC |
| `yocto-queue` | `0.1.0` | MIT |
| `zimmerframe` | `1.1.5` | MIT |

### 3.3 E2E Test npm Packages (`tests/e2e/package-lock.json`, 7 packages)

| Package | Version | License |
|---|---|---|
| `@playwright/test` | `1.65.1` | Apache-2.0 |
| `@types/node` | `22.20.5` | MIT |
| `playwright` | `1.65.1` | Apache-2.0 |
| `playwright-core` | `1.65.1` | Apache-2.0 |
| `qrcode-generator` | `1.4.4` | MIT |
| `typescript` | `5.9.3` | Apache-2.0 |
| `undici-types` | `6.21.0` | MIT |

### 3.4 Flutter / Dart Packages (`mobile/pubspec.lock`, 56 packages)

| Package | Version | Dependency | Source |
|---|---|---|---|
| `args` | `2.7.0` | transitive | hosted |
| `async` | `2.13.1` | transitive | hosted |
| `boolean_selector` | `2.1.2` | transitive | hosted |
| `characters` | `1.4.1` | transitive | hosted |
| `clock` | `1.1.3` | transitive | hosted |
| `code_assets` | `2.2.0` | transitive | hosted |
| `collection` | `1.19.1` | transitive | hosted |
| `crypto` | `3.0.8` | transitive | hosted |
| `fake_async` | `1.3.3` | transitive | hosted |
| `ffi` | `2.2.0` | transitive | hosted |
| `file` | `7.0.1` | transitive | hosted |
| `flutter` | `0.0.0` | direct main | sdk |
| `flutter_lints` | `6.0.0` | direct dev | hosted |
| `flutter_test` | `0.0.0` | direct dev | sdk |
| `flutter_web_plugins` | `0.0.0` | transitive | sdk |
| `hooks` | `2.2.0` | transitive | hosted |
| `jni` | `1.2.1` | transitive | hosted |
| `jni_util` | `1.0.0` | transitive | hosted |
| `leak_tracker` | `11.0.2` | transitive | hosted |
| `leak_tracker_flutter_testing` | `3.0.10` | transitive | hosted |
| `leak_tracker_testing` | `3.0.2` | transitive | hosted |
| `lints` | `6.1.0` | transitive | hosted |
| `logging` | `1.3.0` | transitive | hosted |
| `matcher` | `0.12.20` | transitive | hosted |
| `material_color_utilities` | `0.13.0` | transitive | hosted |
| `meta` | `1.19.0` | transitive | hosted |
| `mobile_scanner` | `6.0.11` | direct main | hosted |
| `objective_c` | `9.6.4` | transitive | hosted |
| `package_config` | `3.0.0` | transitive | hosted |
| `path` | `1.9.1` | transitive | hosted |
| `path_provider_linux` | `2.2.2` | transitive | hosted |
| `path_provider_platform_interface` | `2.1.3` | transitive | hosted |
| `path_provider_windows` | `2.3.0` | transitive | hosted |
| `platform` | `3.2.0` | transitive | hosted |
| `plugin_platform_interface` | `2.1.8` | transitive | hosted |
| `pub_semver` | `2.2.1` | transitive | hosted |
| `record_use` | `1.1.1` | transitive | hosted |
| `shared_preferences` | `2.5.6` | direct main | hosted |
| `shared_preferences_android` | `2.5.5` | transitive | hosted |
| `shared_preferences_foundation` | `2.6.2` | transitive | hosted |
| `shared_preferences_linux` | `2.4.1` | transitive | hosted |
| `shared_preferences_platform_interface` | `2.4.2` | transitive | hosted |
| `shared_preferences_web` | `2.4.3` | transitive | hosted |
| `shared_preferences_windows` | `2.4.1` | transitive | hosted |
| `sky_engine` | `0.0.0` | transitive | sdk |
| `source_span` | `1.10.2` | transitive | hosted |
| `stack_trace` | `1.12.2` | transitive | hosted |
| `stream_channel` | `2.1.4` | transitive | hosted |
| `string_scanner` | `1.4.1` | transitive | hosted |
| `term_glyph` | `1.2.2` | transitive | hosted |
| `test_api` | `0.7.12` | transitive | hosted |
| `vector_math` | `2.4.4` | transitive | hosted |
| `vm_service` | `15.4.0` | transitive | hosted |
| `web` | `1.1.2` | transitive | hosted |
| `xdg_directories` | `1.1.0` | transitive | hosted |
| `yaml` | `3.1.4` | transitive | hosted |
<!-- END GENERATED DEPENDENCIES -->
