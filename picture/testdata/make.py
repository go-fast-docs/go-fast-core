# Copyright 2025-2026 Andrew O'Shei
# SPDX-License-Identifier: Apache-2.0

"""Makes the pictures of TestAgainstPillow and what Pillow reads in them.

Each picture is a file of 23 by 17 pixels, and beside it its pixels as
Pillow decodes them: rgb.png.rgba, four bytes each, or cmyk.jpg.cmyk, the
four inks, 255 of one being solid. Run in this folder with Pillow 11 or later:
python3 make.py
"""
import io, struct, zlib
from PIL import Image, PngImagePlugin

W, H = 23, 17
at = [(x, y) for y in range(H) for x in range(W)]


def image(mode, pixel):
    m = Image.new(mode, (W, H))
    m.putdata([pixel(x, y) for x, y in at])
    return m


def save(name, data, inks=False):
    open(name, "wb").write(data)
    m = Image.open(io.BytesIO(data))
    raw = m.tobytes() if inks else m.convert("RGBA").tobytes()
    open(name + (".cmyk" if inks else ".rgba"), "wb").write(raw)


def file(m, kind, **how):
    b = io.BytesIO()
    m.save(b, kind, **how)
    return b.getvalue()


# Not a colour profile, but it stands where one does.
profile = bytes(range(128)) * 2

soft = image("RGB", lambda x, y: (10 * x, 240 - 12 * y, 5 * x + 7 * y))
save("ycbcr.jpg", file(soft, "JPEG", quality=95, subsampling=0, icc_profile=profile))
save("halved.jpg", file(soft, "JPEG", quality=95, subsampling=2))
save("progressive.jpg", file(soft, "JPEG", quality=95, progressive=True))
save("rgb.jpg", file(soft, "JPEG", quality=95, keep_rgb=True))
save("gray.jpg", file(soft.convert("L"), "JPEG", quality=95, icc_profile=profile))
inks = image("CMYK", lambda x, y: (11 * x, 15 * y, 120 - 5 * x, 6 * y))
cmyk = file(inks, "JPEG", quality=95, icc_profile=profile)
save("cmyk.jpg", cmyk, inks=True)
# The same file said to hold luminance, chrominance and black.
i = cmyk.index(b"Adobe") + 11
save("ycck.jpg", cmyk[:i] + b"\2" + cmyk[i + 1:], inks=True)

gamma = PngImagePlugin.PngInfo()
gamma.add(b"gAMA", struct.pack(">I", 55556))
gamma.add(b"cHRM", struct.pack(">8I", 31270, 32900, 64000, 33000, 30000, 60000, 15000, 6000))
rough = image("RGB", lambda x, y: (x * 37 & 255, y * 91 & 255, (x * y * 13 + x) & 255))
save("rgb.png", file(rough, "PNG", pnginfo=gamma))
save("profile.png", file(rough, "PNG", icc_profile=profile))
save("rgb-trns.png", file(rough, "PNG", transparency=(37, 91, 14)))
save("rgba.png", file(image("RGBA", lambda x, y: (x * 37 & 255, y * 91 & 255, 99, 11 * x)), "PNG"))
gray = image("L", lambda x, y: (x * 7 + y * 29) & 255)
save("gray.png", file(gray, "PNG", pnginfo=gamma))
save("gray-trns.png", file(gray, "PNG", transparency=29, pnginfo=gamma))
save("gray-alpha.png", file(image("LA", lambda x, y: (x * 7 + y * 29 & 255, 250 - y)), "PNG"))
save("bits.png", file(image("1", lambda x, y: 255 * (x * y % 3 == 0)), "PNG"))
table = image("P", lambda x, y: (x + y) % 5)
table.putpalette([0, 0, 0, 255, 0, 0, 0, 200, 0, 0, 0, 180, 250, 250, 90])
save("table.png", file(table, "PNG", transparency=bytes([255, 0, 120]), pnginfo=gamma))


def chunk(kind, data):
    return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))


# Pillow writes no interlaced PNG: the seven passes of rough, each row
# with no filter.
rows = b""
for x0, y0, dx, dy in ((0, 0, 8, 8), (4, 0, 8, 8), (0, 4, 4, 8), (2, 0, 4, 4), (0, 2, 2, 4), (1, 0, 2, 2), (0, 1, 1, 2)):
    for y in range(y0, H, dy):
        rows += b"\0" + b"".join(bytes(rough.getpixel((x, y))) for x in range(x0, W, dx))
save("interlaced.png", b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", W, H, 8, 2, 0, 0, 1)) + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b""))
