#!/usr/bin/env python3
"""Unit tests for Gungnir VPN SVG/ICO icon generation and HiDPI multi-size invariants."""

from __future__ import annotations

import struct
import sys
import tempfile
import unittest
import zlib
from pathlib import Path

SCRIPTS_DIR = Path(__file__).resolve().parents[1]
REPO_ROOT = SCRIPTS_DIR.parents[1]
if str(SCRIPTS_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPTS_DIR))

import gen_icons  # noqa: E402


def _make_solid_rgba_png(size: int, rgba: tuple[int, int, int, int]) -> bytes:
    """Create a minimal valid 8-bit RGBA PNG where top-left pixel is transparent."""
    raw_rows = bytearray()
    for y in range(size):
        raw_rows.append(0)  # filter type 0
        for x in range(size):
            if x == 0 and y == 0:
                raw_rows.extend((0, 0, 0, 0))
            else:
                raw_rows.extend(rgba)

    def _chunk(tag: bytes, data: bytes) -> bytes:
        crc = zlib.crc32(tag + data) & 0xFFFFFFFF
        return struct.pack(">I4s", len(data), tag) + data + struct.pack(">I", crc)

    ihdr = struct.pack(">IIBBBBB", size, size, 8, 6, 0, 0, 0)
    idat = zlib.compress(bytes(raw_rows))
    return gen_icons.PNG_SIGNATURE + _chunk(b"IHDR", ihdr) + _chunk(b"IDAT", idat) + _chunk(b"IEND", b"")


class IconGeneratorTests(unittest.TestCase):
    def test_committed_svg_sources_match_generator(self) -> None:
        for spec in gen_icons.default_icon_specs():
            svg_path = REPO_ROOT / spec.svg_rel_path
            self.assertTrue(svg_path.is_file(), f"missing SVG source: {svg_path}")
            self.assertEqual(svg_path.read_text(encoding="utf-8"), spec.svg_content)

    def test_committed_ico_files_have_all_hidpi_sizes_and_alpha(self) -> None:
        for spec in gen_icons.default_icon_specs():
            ico_path = REPO_ROOT / spec.ico_rel_path
            report = gen_icons.verify_ico_file(ico_path, spec.sizes)
            self.assertEqual(tuple(r["size"] for r in report), spec.sizes)
            if 256 in spec.sizes:
                self.assertEqual(report[-1]["format"], "PNG")

    def test_ico_packer_roundtrip_bmp_and_png(self) -> None:
        frames = [
            (16, _make_solid_rgba_png(16, (240, 240, 240, 255))),
            (256, _make_solid_rgba_png(256, (0, 255, 85, 255))),
        ]
        ico_bytes = gen_icons.build_ico_bytes(frames)
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "test.ico"
            out.write_bytes(ico_bytes)
            report = gen_icons.verify_ico_file(out, (16, 256))
            self.assertEqual(report[0]["format"], "BMP")
            self.assertEqual(report[1]["format"], "PNG")


if __name__ == "__main__":
    unittest.main()
