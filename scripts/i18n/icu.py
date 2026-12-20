"""ICU MessageFormat subset parser and validator.

Supports:
  - Simple interpolation: {name}
  - plural: {count, plural, =0{...} one{...} other{...}}  (with # inside branch)
  - select: {mode, select, a{...} other{...}}
  - Nested messages inside plural/select branches.
Rejects:
  - Unmatched/stray '{' or '}' outside ICU syntax.
  - plural/select missing an 'other' branch.
"""

from __future__ import annotations

from dataclasses import dataclass, field
import re

IDENT_RE = re.compile(r"^[a-zA-Z_][a-zA-Z0-9_.-]*$")
BRANCH_KEY_RE = re.compile(r"^(=-?\d+|[a-zA-Z0-9_.-]+)$")


@dataclass
class Node:
    kind: str  # "text" | "var" | "plural" | "select"
    value: str = ""
    branches: dict[str, list["Node"]] = field(default_factory=dict)


class ICUParseError(ValueError):
    pass


def _skip_ws(s: str, i: int) -> int:
    while i < len(s) and s[i] in " \t\r\n":
        i += 1
    return i


def _parse_sequence(s: str, i: int, stop_at_brace: bool) -> tuple[list[Node], int]:
    nodes: list[Node] = []
    buf: list[str] = []

    def flush():
        if buf:
            nodes.append(Node(kind="text", value="".join(buf)))
            buf.clear()

    n = len(s)
    while i < n:
        ch = s[i]
        if ch == "}":
            if stop_at_brace:
                flush()
                return nodes, i
            raise ICUParseError(f"Unmatched '}}' at index {i}")
        if ch == "{":
            flush()
            node, i = _parse_arg(s, i + 1)
            nodes.append(node)
            continue
        buf.append(ch)
        i += 1
    if stop_at_brace:
        raise ICUParseError("Unclosed '{' in ICU message")
    flush()
    return nodes, i


def _parse_arg(s: str, i: int) -> tuple[Node, int]:
    n = len(s)
    i = _skip_ws(s, i)
    start = i
    while i < n and s[i] not in ",}":
        i += 1
    name = s[start:i].strip()
    if not name or not IDENT_RE.match(name):
        raise ICUParseError(f"Invalid placeholder name {name!r} at index {start}")
    if i >= n:
        raise ICUParseError(f"Unclosed placeholder '{{{name}}}'")
    if s[i] == "}":
        return Node(kind="var", value=name), i + 1

    # s[i] == ','
    i = _skip_ws(s, i + 1)
    start_kind = i
    while i < n and s[i] not in ",}":
        i += 1
    kind = s[start_kind:i].strip()
    if kind not in ("plural", "select"):
        raise ICUParseError(f"Unsupported ICU type {kind!r} for '{name}'")
    if i >= n or s[i] != ",":
        raise ICUParseError(f"Expected ',' after {kind} for '{name}'")
    i += 1

    branches: dict[str, list[Node]] = {}
    while True:
        i = _skip_ws(s, i)
        if i >= n:
            raise ICUParseError(f"Unclosed {kind} block for '{name}'")
        if s[i] == "}":
            i += 1
            break
        start_bk = i
        while i < n and s[i] not in "{ \t\r\n}":
            i += 1
        bkey = s[start_bk:i].strip()
        if not bkey or not BRANCH_KEY_RE.match(bkey):
            raise ICUParseError(f"Invalid branch selector {bkey!r} in {kind} '{name}'")
        i = _skip_ws(s, i)
        if i >= n or s[i] != "{":
            raise ICUParseError(f"Expected '{{' for branch {bkey!r} in {kind} '{name}'")
        bnodes, i = _parse_sequence(s, i + 1, stop_at_brace=True)
        if i >= n or s[i] != "}":
            raise ICUParseError(f"Expected '}}' after branch {bkey!r} in {kind} '{name}'")
        i += 1
        branches[bkey] = bnodes

    if "other" not in branches:
        raise ICUParseError(f"{kind} '{name}' is missing required 'other' branch")
    return Node(kind=kind, value=name, branches=branches), i


def parse_icu(msg: str) -> list[Node]:
    nodes, idx = _parse_sequence(msg, 0, stop_at_brace=False)
    if idx != len(msg):
        raise ICUParseError(f"Unexpected trailing content at index {idx}")
    return nodes


def extract_params(msg: str) -> dict[str, str]:
    """Return {param_name: inferred_kind} where kind in {'var','plural','select'}."""
    nodes = parse_icu(msg)
    out: dict[str, str] = {}

    def walk(ns: list[Node]):
        for nd in ns:
            if nd.kind == "var":
                out.setdefault(nd.value, "var")
            elif nd.kind in ("plural", "select"):
                out[nd.value] = nd.kind
                for b in nd.branches.values():
                    walk(b)

    walk(nodes)
    return out


def ordered_params(msg: str) -> list[str]:
    """Return parameter names in order of first appearance."""
    nodes = parse_icu(msg)
    out: list[str] = []
    seen: set[str] = set()

    def walk(ns: list[Node]):
        for nd in ns:
            if nd.kind in ("var", "plural", "select"):
                if nd.value not in seen:
                    seen.add(nd.value)
                    out.append(nd.value)
                if nd.kind in ("plural", "select"):
                    for b in nd.branches.values():
                        walk(b)

    walk(nodes)
    return out


def validate_icu(msg: str) -> list[str]:
    try:
        parse_icu(msg)
        return []
    except ICUParseError as exc:
        return [str(exc)]
