# -*- coding: utf-8 -*-
"""PNG 裁剪 + 最近邻放大（只用标准库 zlib/struct，本机 pip 不通 pypi）。

用途：把 run_verify 的整屏截图裁出「统计卡片」那一小块并放大，人眼核对版式。
用法：python crop_png.py <src.png> <out.png> <x> <y> <w> <h> <scale>
"""
import sys
import zlib
import struct


def read_png(path):
    d = open(path, "rb").read()
    assert d[:8] == b"\x89PNG\r\n\x1a\n", "not a png"
    pos = 8
    idat = b""
    w = h = bitd = ctype = None
    plte = None
    while pos < len(d):
        ln = struct.unpack(">I", d[pos:pos + 4])[0]
        typ = d[pos + 4:pos + 8]
        body = d[pos + 8:pos + 8 + ln]
        if typ == b"IHDR":
            w, h, bitd, ctype, comp, filt, inter = struct.unpack(">IIBBBBB", body)
            assert bitd == 8, "only 8-bit supported (got %d)" % bitd
            assert inter == 0, "interlaced not supported"
        elif typ == b"PLTE":
            plte = body
        elif typ == b"IDAT":
            idat += body
        elif typ == b"IEND":
            break
        pos += 12 + ln
    raw = zlib.decompress(idat)
    ch = {0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[ctype]
    stride = w * ch
    out = bytearray(h * stride)
    prev = bytearray(stride)
    p = 0
    for y in range(h):
        f = raw[p]
        p += 1
        line = bytearray(raw[p:p + stride])
        p += stride
        if f == 1:
            for i in range(ch, stride):
                line[i] = (line[i] + line[i - ch]) & 255
        elif f == 2:
            for i in range(stride):
                line[i] = (line[i] + prev[i]) & 255
        elif f == 3:
            for i in range(stride):
                a = line[i - ch] if i >= ch else 0
                line[i] = (line[i] + ((a + prev[i]) >> 1)) & 255
        elif f == 4:
            for i in range(stride):
                a = line[i - ch] if i >= ch else 0
                b = prev[i]
                c = prev[i - ch] if i >= ch else 0
                pa, pb, pc = abs(b - c), abs(a - c), abs(a + b - 2 * c)
                pr = a if (pa <= pb and pa <= pc) else (b if pb <= pc else c)
                line[i] = (line[i] + pr) & 255
        out[y * stride:(y + 1) * stride] = line
        prev = line
    return w, h, ch, bytes(out), plte, ctype


def write_png(path, w, h, rgb):
    stride = w * 3
    raw = bytearray()
    for y in range(h):
        raw.append(0)
        raw += rgb[y * stride:(y + 1) * stride]

    def chunk(typ, body):
        return (struct.pack(">I", len(body)) + typ + body
                + struct.pack(">I", zlib.crc32(typ + body) & 0xFFFFFFFF))

    ihdr = struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)
    data = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IDAT", zlib.compress(bytes(raw), 9)) + chunk(b"IEND", b"")
    open(path, "wb").write(data)


def main():
    src, dst, x, y, cw, chh, scale = sys.argv[1], sys.argv[2], *(int(v) for v in sys.argv[3:8])
    w, h, ch, px, plte, ctype = read_png(src)
    print("src %dx%d ch=%d ctype=%d" % (w, h, ch, ctype))
    x = max(0, min(x, w - 1)); y = max(0, min(y, h - 1))
    cw = min(cw, w - x); chh = min(chh, h - y)

    def rgbat(px_, py_):
        i = (py_ * w + px_) * ch
        if ctype == 3 and plte:
            idx = px[i]
            return plte[idx * 3], plte[idx * 3 + 1], plte[idx * 3 + 2]
        if ch == 1:
            v = px[i]; return v, v, v
        if ch == 2:
            v = px[i]; return v, v, v
        return px[i], px[i + 1], px[i + 2]

    ow, oh = cw * scale, chh * scale
    buf = bytearray(ow * oh * 3)
    for oy in range(oh):
        sy = y + oy // scale
        for ox in range(ow):
            sx = x + ox // scale
            r, g, b = rgbat(sx, sy)
            j = (oy * ow + ox) * 3
            buf[j] = r; buf[j + 1] = g; buf[j + 2] = b
    write_png(dst, ow, oh, bytes(buf))
    print("wrote %s  %dx%d (crop %d,%d %dx%d x%d)" % (dst, ow, oh, x, y, cw, chh, scale))


if __name__ == "__main__":
    main()
