#!/usr/bin/env python3
"""Thin wrapper delegating to scripts/i18n/qi18n.py check."""

from __future__ import annotations

from pathlib import Path
import subprocess
import sys

ROOT = Path(__file__).resolve().parent.parent
QI18N = ROOT / "scripts" / "i18n" / "qi18n.py"


def main() -> int:
    cmd = [sys.executable, str(QI18N), "check", *sys.argv[1:]]
    return subprocess.call(cmd, cwd=str(ROOT))


if __name__ == "__main__":
    raise SystemExit(main())
