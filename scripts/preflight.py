#!/usr/bin/env python3
"""qing 推送 / 发版前本地统一预检门禁（<15s 拦截跨平台编译、令牌漂移、规范铁律与版本不一致）。

用法：
  python3 scripts/preflight.py              # 运行全套快速静态与跨平台检查（推荐每次 git push 前执行）
  python3 scripts/preflight.py --with-test  # 额外运行 Go 后端全量单测（-tags http2legacy）
"""

from __future__ import annotations

import argparse
import os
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

    # 5. 前端静态检查、双真源令牌对齐与规范铁律 lint
    if (FRONTEND_DIR / "node_modules").is_dir():
        run_step("5a/6 SVG Sprite 图标双真源校验 (icons:check)", [npm_bin, "run", "icons:check"], cwd=FRONTEND_DIR)
        run_step("5b/6 前后端设计令牌双真源校验 (tokens:check)", [npm_bin, "run", "tokens:check"], cwd=FRONTEND_DIR)
        run_step("5c/6 Svelte 组件类型诊断 (svelte-check)", [npm_bin, "run", "check"], cwd=FRONTEND_DIR)
        run_step("5d/6 TypeScript 严格类型检查 (tsc --noEmit)", [npm_bin, "run", "typecheck"], cwd=FRONTEND_DIR)
        run_step("5e/6 ESLint 规范铁律全量校验 (lint)", [npm_bin, "run", "lint"], cwd=FRONTEND_DIR)
        run_step("5f/6 ESLint 反例样本校验 (lint:counterexamples)", [npm_bin, "run", "lint:counterexamples"], cwd=FRONTEND_DIR)
    else:
        print("\n==> 5/6 跳过 frontend 检查（未安装 frontend/node_modules）", flush=True)

    # 6. 可选：后端 Go 全量单测
    if args.with_test:
        run_step(
            "6/6 Go 后端全量单测 (CGO=0, -tags http2legacy)",
            [go_bin, "test", "-tags", "http2legacy", "./internal/...", "./tools/paritydump/..."],
            cwd=CORE_DIR,
            extra_env={"CGO_ENABLED": "0"},
        )
    else:
        print("\n==> 6/6 Go 单测未启用（需全量单测请加 --with-test 或跑 qingctl.py gotest）", flush=True)

    print("\n✅ preflight 全部通过，可安全提交并推送。", flush=True)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
