"""Deterministic pseudo-localization (en-XA) that preserves ICU placeholders."""

from __future__ import annotations

from .icu import Node, parse_icu

_MAP = str.maketrans(
    "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ",
    "àƀƈđéƒğĥîĵķĺḿñöþǫřšţüṽẅẍýžÀƁƇĐÉƑĞĤÎĴĶĹḾÑÖÞǪŘŠŢÜṼẄẌÝŽ",
)


def _pseudo_text(s: str) -> str:
    if not s.strip():
        return s
    return s.translate(_MAP)


def _render_nodes(nodes: list[Node], in_plural: bool = False) -> str:
    parts: list[str] = []
    for nd in nodes:
        if nd.kind == "text":
            parts.append(_pseudo_text(nd.value))
        elif nd.kind == "var":
            parts.append("{" + nd.value + "}")
        elif nd.kind in ("plural", "select"):
            bparts = []
            for bk, bnodes in nd.branches.items():
                bparts.append(f"{bk}{{{_render_nodes(bnodes, in_plural=(nd.kind == 'plural'))}}}")
            parts.append(f"{{{nd.value}, {nd.kind}, {' '.join(bparts)}}}")
    return "".join(parts)


def pseudolocalize(msg: str) -> str:
    if not msg:
        return msg
    try:
        nodes = parse_icu(msg)
    except Exception:
        return f"[{_pseudo_text(msg)}]"
    inner = _render_nodes(nodes)
    # Add mild expansion marker so truncation bugs stand out
    pad_len = max(2, min(8, len(msg) // 6))
    return "[" + inner + ("·" * pad_len) + "]"
