#!/usr/bin/env python3
"""qing 推送 / 发版前本地统一预检门禁（<15s 拦截跨平台编译、令牌漂移、规范铁律与版本不一致）。

用法：
  python3 scripts/preflight.py              # 运行全套快速静态与跨平台检查（推荐每次 git push 前执行）
  python3 scripts/preflight.py --with-test  # 额外运行 Go 后端全量单测（-tags http2legacy）
"""

from __future__ import annotations

import argparse
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

if hasattr(sys.stdout, "reconfigure"):
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    except Exception:
        pass

ROOT = Path(__file__).resolve().parent.parent
CORE_DIR = ROOT / "src" / "core"
FRONTEND_DIR = ROOT / "frontend"


def resolve_go() -> str:
    env_go = os.environ.get("QING_GO", "").strip()
    if env_go and Path(env_go).is_file():
        return env_go
    found = shutil.which("go")
    if found:
        return found
    for cand in (
        Path(r"D:\AndroidDev\go\bin\go.exe"),
        Path(r"C:\Program Files\Go\bin\go.exe"),
    ):
        if cand.is_file():
            return str(cand)
    return "go"


def resolve_mingw_bin() -> str | None:
    env_mw = os.environ.get("QING_MINGW", "").strip()
    if env_mw and Path(env_mw).is_dir():
        return env_mw
    gcc = shutil.which("gcc")
    if gcc:
        return str(Path(gcc).resolve().parent)
    home = Path.home()
    for cand in (
        home / "mingw64" / "bin",
        Path(r"D:\Program Files\w64devkit\w64devkit\bin"),
        Path(r"C:\Users\Administrator\mingw64\bin"),
    ):
        if (cand / "gcc.exe").is_file() or (cand / "gcc").is_file():
            return str(cand)
    return None


def resolve_npm() -> str:
    found = shutil.which("npm.cmd") or shutil.which("npm")
    if found:
        return found
    for cand in (
        Path(r"D:\Program Files\nodejs\npm.cmd"),
        Path(r"C:\Program Files\nodejs\npm.cmd"),
    ):
        if cand.is_file():
            return str(cand)
    return "npm"


def resolve_go_env() -> dict[str, str]:
    extra: dict[str, str] = {"GOTOOLCHAIN": "local"}
    if not os.environ.get("GOPROXY", "").strip():
        extra["GOPROXY"] = "https://goproxy.cn,https://proxy.golang.org,direct"
    gp = os.environ.get("QING_GOPATH", "").strip() or os.environ.get("GOPATH", "").strip()
    if not gp and Path(r"D:\cmfa\toolchain\gopath").is_dir():
        gp = r"D:\cmfa\toolchain\gopath"
    if gp:
        extra["GOPATH"] = gp
    gc = os.environ.get("QING_GOCACHE", "").strip() or os.environ.get("GOCACHE", "").strip()
    if not gc and Path(r"D:\cmfa\toolchain\gocache").is_dir():
        gc = r"D:\cmfa\toolchain\gocache"
    if gc:
        extra["GOCACHE"] = gc
    return extra


def run_step(title: str, cmd: list[str], cwd: Path = ROOT, extra_env: dict[str, str] | None = None) -> None:
    print(f"\n==> {title}", flush=True)
    env = os.environ.copy()
    if extra_env:
        env.update(extra_env)
    res = subprocess.run(cmd, cwd=str(cwd), env=env)
    if res.returncode != 0:
        print(f"\n[FAIL] 门禁阻断于：{title} (exit={res.returncode})", file=sys.stderr, flush=True)
        sys.exit(res.returncode)


def check_linux_test_compile(go_bin: str, go_base_env: dict[str, str]) -> None:
    """在任意宿主系统下交叉编译 Linux 全量测试包（拦截 !windows / linux 专属测试编译错误）。"""
    title = "4d/6 Go test — Linux 全包测试交叉编译校验 (GOOS=linux CGO=0)"
    print(f"\n==> {title}", flush=True)
    env = os.environ.copy()
    env.update({**go_base_env, "CGO_ENABLED": "0", "GOOS": "linux", "GOARCH": "amd64"})
    lst = subprocess.run(
        [go_bin, "list", "-tags", "http2legacy", "./internal/...", "./tools/paritydump/..."],
        cwd=str(CORE_DIR),
        env=env,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    if lst.returncode != 0:
        print(lst.stdout + lst.stderr, file=sys.stderr, flush=True)
        print(f"\n[FAIL] 门禁阻断于：{title} (go list exit={lst.returncode})", file=sys.stderr, flush=True)
        sys.exit(lst.returncode)

    pkgs = [p.strip() for p in lst.stdout.splitlines() if p.strip()]
    compiled = 0
    for pkg in pkgs:
        res = subprocess.run(
            [go_bin, "test", "-tags", "http2legacy", "-c", "-o", os.devnull, pkg],
            cwd=str(CORE_DIR),
            env=env,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
        )
        if res.returncode != 0:
            print(f"[FAIL] Linux 测试编译失败: {pkg}\n{res.stdout}{res.stderr}", file=sys.stderr, flush=True)
            print(f"\n[FAIL] 门禁阻断于：{title} (exit={res.returncode})", file=sys.stderr, flush=True)
            sys.exit(res.returncode)
        compiled += 1
    print(f"OK linux-test-compile — {compiled} 个包在 GOOS=linux 下测试编译全部通过", flush=True)


def check_linux_stub_test_parity() -> None:
    """核验云端性能放宽基础设施与 Windows 专属模块的 Linux 桩契约单测齐备。"""
    title = "4e/6 Linux 适配与云端性能放宽测试清单校验"
    print(f"\n==> {title}", flush=True)
    required = [
        "internal/testutil/ci_timing.go",
        "internal/testutil/ci_timing_test.go",
        "internal/sysops/sysops_other_test.go",
        "internal/sysproc/sysproc_other_test.go",
        "internal/tun/device_other_test.go",
        "internal/ai/tools_shell_other_test.go",
        "internal/ai/secret_protector_stub_test.go",
        "internal/uisrv/ai_protector_stub_test.go",
    ]
    missing = [rel for rel in required if not (CORE_DIR / rel).is_file()]
    if missing:
        print(
            "缺少以下 Linux 适配或云端性能放宽测试文件：\n  - " + "\n  - ".join(missing),
            file=sys.stderr,
            flush=True,
        )
        print(f"\n[FAIL] 门禁阻断于：{title}", file=sys.stderr, flush=True)
        sys.exit(1)
    print(f"OK linux-test-parity — 已核验 {len(required)} 个云端放宽与 Linux 适配测试真源文件", flush=True)


def check_css_no_jitter() -> None:
    """前置 tests/e2e/tests/ui-no-jitter.spec.ts 的静态 CSS 防抖巡检（四类抖动源 0 违规）。"""
    title = "5g/6 静态 CSS 防像素抖动巡检 (ui-no-jitter 同源规则)"
    print(f"\n==> {title}", flush=True)
    uisrv_dir = CORE_DIR / "internal" / "uisrv"
    css_files = sorted(uisrv_dir.rglob("*.css"))
    if len(css_files) < 15:
        print(f"\n[FAIL] 门禁阻断于：{title} (仅发现 {len(css_files)} 个 CSS 文件，预期 >=15)", file=sys.stderr, flush=True)
        sys.exit(1)

    rule_re = re.compile(r"([^{}@]+)\{([^{}]+)\}")
    hover_filter_re = re.compile(r"\bfilter\s*:\s*(?!none\b)")
    interactive_scale_re = re.compile(r"\btransform\s*:\s*[^;]*scale\(")
    hover_display_re = re.compile(r"\bdisplay\s*:\s*(flex|inline-flex|block|grid)\b")
    modal_sel_re = re.compile(r"\.(redlg|rpd|cgdlg|namedlg|qr-dialog)\b|#gwDlg\b")
    modal_half_re = re.compile(r"translate\([^)]*-50%")

    violations: list[str] = []
    for f in css_files:
        rel = f.relative_to(uisrv_dir).as_posix()
        raw = f.read_text(encoding="utf-8", errors="replace")
        clean = re.sub(r"/\*[\s\S]*?\*/", "", raw)
        for m in rule_re.finditer(clean):
            sel = re.sub(r"\s+", " ", m.group(1)).strip()
            body = re.sub(r"\s+", " ", m.group(2)).strip()
            if ":hover" in sel and hover_filter_re.search(body):
                violations.append(f"[hover-filter] {rel} | {sel} => {body}")
            if (":hover" in sel or ":active" in sel) and interactive_scale_re.search(body):
                violations.append(f"[interactive-scale] {rel} | {sel} => {body}")
            if ":hover" in sel and hover_display_re.search(body):
                violations.append(f"[hover-display] {rel} | {sel} => {body}")
            if modal_sel_re.search(sel) and modal_half_re.search(body):
                violations.append(f"[modal-half-pixel] {rel} | {sel} => {body}")

    if violations:
        print("\n".join(violations), file=sys.stderr, flush=True)
        print(f"\n[FAIL] 门禁阻断于：{title} (发现 {len(violations)} 处防抖违规)", file=sys.stderr, flush=True)
        sys.exit(1)
    print(f"OK css-no-jitter — 扫描 {len(css_files)} 个 CSS 文件，0 处防抖违规", flush=True)


def check_no_tracked_frontend_dist() -> None:
    """确认 Vite 前端构建产物 dist/app 未被 Git 误追踪，避免污染 CI 无产物态覆盖。"""
    title = "5h/6 无前端构建产物入库校验 (uisrv/dist/app 未被 Git 追踪)"
    print(f"\n==> {title}", flush=True)
    git_bin = shutil.which("git")
    if not git_bin:
        for cand in (Path(r"C:\Program Files\Git\cmd\git.exe"), Path(r"D:\Program Files\Git\cmd\git.exe")):
            if cand.is_file():
                git_bin = str(cand)
                break
    if not git_bin:
        print("WARN 跳过 git ls-files 检查（未找到 git 可执行文件）", flush=True)
        return
    res = subprocess.run(
        [git_bin, "ls-files", "src/core/internal/uisrv/dist/app"],
        cwd=str(ROOT),
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    if res.returncode != 0:
        print(res.stderr, file=sys.stderr, flush=True)
        sys.exit(res.returncode)
    tracked = [ln.strip() for ln in res.stdout.splitlines() if ln.strip()]
    if tracked:
        print("以下 Vite 构建产物被 Git 追踪（应保持仅 gitignore，勿提交入库）：\n  - " + "\n  - ".join(tracked), file=sys.stderr, flush=True)
        print(f"\n[FAIL] 门禁阻断于：{title}", file=sys.stderr, flush=True)
        sys.exit(1)
    print("OK dist-clean — src/core/internal/uisrv/dist/app 无误追踪产物", flush=True)


def main() -> int:
    ap = argparse.ArgumentParser(description="qing 推送与发版前统一预检门禁")
    ap.add_argument("--with-test", action="store_true", help="同时运行 Go 后端全量单测")
    args = ap.parse_args()

    py = sys.executable
    go_bin = resolve_go()
    go_base_env = resolve_go_env()
    mingw_bin = resolve_mingw_bin()
    npm_bin = resolve_npm()

    # 1. 多端版本号与 CHANGELOG 规范校验
    run_step("1/6 多端版本号与更新说明校验 (release-notes.py --check)", [py, "scripts/release-notes.py", "--check"])

    # 2. Magisk 证书包确定性校验
    run_step("2/6 Magisk 证书模块包校验 (build-magisk-zip.py --check)", [py, "scripts/build-magisk-zip.py", "--check"])

    # 3. 桌面壳跨平台符号对称性校验（拦截 main.go 直引 Windows 专有符号）
    run_step("3/6 桌面壳跨平台符号对称性校验 (check-desktop-crossplatform.py)", [py, "scripts/check-desktop-crossplatform.py"])

    # 3b. 多语言 5 语种词典齐备性与占位符一致性校验
    run_step("3b/6 多语言词典一致性校验 (check-i18n.py)", [py, "scripts/check-i18n.py"])

    # 4. 多平台 Go 静态检查（必须带 -tags http2legacy）
    run_step(
        "4a/6 Go vet — macOS/darwin (CGO=0, purego)",
        [go_bin, "vet", "-tags", "http2legacy purego", "./internal/...", "./cmd/core", "./cmd/desktop-mac"],
        cwd=CORE_DIR,
        extra_env={**go_base_env, "CGO_ENABLED": "0", "GOOS": "darwin", "GOARCH": "arm64"},
    )
    run_step(
        "4b/6 Go vet — Linux 内核与工具 (CGO=0)",
        [go_bin, "vet", "-tags", "http2legacy", "./internal/...", "./cmd/core", "./tools/paritydump"],
        cwd=CORE_DIR,
        extra_env={**go_base_env, "CGO_ENABLED": "0", "GOOS": "linux", "GOARCH": "amd64"},
    )
    if sys.platform == "win32" and mingw_bin:
        path_with_mingw = mingw_bin + os.pathsep + os.environ.get("PATH", "")
        run_step(
            "4c/6 Go vet — Windows 桌面壳 (CGO=1)",
            [go_bin, "vet", "-unsafeptr=false", "-tags", "http2legacy", "./internal/...", "./cmd/core", "./cmd/desktop"],
            cwd=CORE_DIR,
            extra_env={**go_base_env, "CGO_ENABLED": "1", "GOOS": "windows", "GOARCH": "amd64", "PATH": path_with_mingw},
        )
    elif shutil.which("x86_64-w64-mingw32-gcc"):
        run_step(
            "4c/6 Go vet — Windows 桌面壳交叉检查 (CGO=1, MinGW)",
            [go_bin, "vet", "-unsafeptr=false", "-tags", "http2legacy", "./internal/...", "./cmd/core", "./cmd/desktop"],
            cwd=CORE_DIR,
            extra_env={
                **go_base_env,
                "CGO_ENABLED": "1",
                "GOOS": "windows",
                "GOARCH": "amd64",
                "CC": "x86_64-w64-mingw32-gcc",
                "CXX": "x86_64-w64-mingw32-g++",
            },
        )
    check_linux_test_compile(go_bin, go_base_env)
    check_linux_stub_test_parity()

    # 5. 前端静态检查、双真源令牌对齐、规范铁律 lint 与防抖静态巡检
    if (FRONTEND_DIR / "node_modules").is_dir():
        run_step("5a/6 SVG Sprite 图标双真源校验 (icons:check)", [npm_bin, "run", "icons:check"], cwd=FRONTEND_DIR)
        run_step("5b/6 前后端设计令牌双真源校验 (tokens:check)", [npm_bin, "run", "tokens:check"], cwd=FRONTEND_DIR)
        run_step("5c/6 Svelte 组件类型诊断 (svelte-check)", [npm_bin, "run", "check"], cwd=FRONTEND_DIR)
        run_step("5d/6 TypeScript 严格类型检查 (tsc --noEmit)", [npm_bin, "run", "typecheck"], cwd=FRONTEND_DIR)
        run_step("5e/6 ESLint 规范铁律全量校验 (lint)", [npm_bin, "run", "lint"], cwd=FRONTEND_DIR)
        run_step("5f/6 ESLint 反例样本校验 (lint:counterexamples)", [npm_bin, "run", "lint:counterexamples"], cwd=FRONTEND_DIR)
    else:
        print("\n==> 5/6 跳过 frontend node 检查（未安装 frontend/node_modules）", flush=True)
    check_css_no_jitter()
    check_no_tracked_frontend_dist()

    # 6. 可选：后端 Go 全量单测
    if args.with_test:
        run_step(
            "6/6 Go 后端全量单测 (CGO=0, -tags http2legacy)",
            [go_bin, "test", "-tags", "http2legacy", "./internal/...", "./tools/paritydump/..."],
            cwd=CORE_DIR,
            extra_env={**go_base_env, "CGO_ENABLED": "0"},
        )
    else:
        print("\n==> 6/6 Go 单测未启用（需全量单测请加 --with-test 或跑 qingctl.py gotest）", flush=True)

    print("\n✅ preflight 全部通过，可安全提交并推送。", flush=True)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
