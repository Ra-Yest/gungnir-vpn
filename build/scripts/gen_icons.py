#!/usr/bin/env python3
"""Reproducible SVG -> multi-size Windows ICO generator and verifier for Gungnir VPN."""

from __future__ import annotations

import argparse
import base64
import http.server
import json
import os
import shutil
import struct
import subprocess
import sys
import tempfile
import threading
import zlib
from dataclasses import dataclass
from pathlib import Path

APP_ICON_SIZES: tuple[int, ...] = (16, 20, 24, 32, 40, 48, 64, 96, 128, 256)
TRAY_ICON_SIZES: tuple[int, ...] = (16, 20, 24, 32, 40, 48, 64)

BLADE_POINTS = "494,17 274,144 273,220 339,155 358,176 294,240 369,240"
GUARD_LONG_POINTS = (
    "244,187 215,208 215,247 181,281 196,299 -147,635 -127,655 "
    "216,318 232,334 266,299 306,299 327,270 245,270"
)
GUARD_SHORT_POINTS = (
    "244,187 215,208 215,247 181,281 196,299 142,352 162,371 "
    "216,318 232,334 266,299 306,299 327,270 245,270"
)

TRAY_COLORS: dict[str, str] = {
    "tray_grey": "#f0f0f0",
    "tray_green": "#00ff55",
    "tray_yellow": "#f5b83d",
    "tray_red": "#ff2d2d",
}

PNG_SIGNATURE = b"\x89PNG\r\n\x1a\n"


@dataclass(frozen=True)
class IconSpec:
    name: str
    svg_rel_path: str
    ico_rel_path: str
    sizes: tuple[int, ...]
    svg_content: str


def build_app_icon_svg() -> str:
    """Return canonical SVG source for the main Gungnir VPN app and installer icon."""
    return (
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="210 153 573 573">\n'
        "  <defs>\n"
        '    <linearGradient id="tile" x1="0" y1="0" x2="0" y2="1">\n'
        '      <stop offset="0" stop-color="#222226"/>\n'
        '      <stop offset="1" stop-color="#18181b"/>\n'
        "    </linearGradient>\n"
        '    <linearGradient id="silver-cs" x1="290" y1="260" x2="700" y2="640" gradientUnits="userSpaceOnUse">\n'
        '      <stop offset="0" stop-color="#8d8f94"/>\n'
        '      <stop offset="0.3" stop-color="#f4f4f5"/>\n'
        '      <stop offset="0.55" stop-color="#a7a8ac"/>\n'
        '      <stop offset="0.8" stop-color="#e4e4e6"/>\n'
        '      <stop offset="1" stop-color="#9a9ba0"/>\n'
        "    </linearGradient>\n"
        '    <linearGradient id="silver-spear" x1="-130" y1="640" x2="494" y2="17" gradientUnits="userSpaceOnUse">\n'
        '      <stop offset="0" stop-color="#8d8f94"/>\n'
        '      <stop offset="0.3" stop-color="#f4f4f5"/>\n'
        '      <stop offset="0.55" stop-color="#a7a8ac"/>\n'
        '      <stop offset="0.8" stop-color="#e4e4e6"/>\n'
        '      <stop offset="1" stop-color="#9a9ba0"/>\n'
        "    </linearGradient>\n"
        '    <clipPath id="tile-clip">\n'
        '      <rect x="210" y="153" width="573" height="573" rx="125"/>\n'
        "    </clipPath>\n"
        "  </defs>\n"
        '  <g clip-path="url(#tile-clip)">\n'
        '    <rect x="210" y="153" width="573" height="573" rx="125" fill="url(#tile)"/>\n'
        '    <g transform="translate(0,-8)">\n'
        '      <polygon points="493,246 562,316 530,348 494,312 360,447 415,502 385,533 295,447" fill="url(#silver-cs)"/>\n'
        '      <polygon points="500,424 688,424 698,452 497,655 421,578 453,541 496,588 601,484 518,484" fill="url(#silver-cs)"/>\n'
        '      <g transform="translate(716,213) scale(0.72) translate(-494,-17)" '
        'fill="url(#silver-spear)" stroke="#1d1d21" stroke-width="22.2" '
        'stroke-linejoin="round" paint-order="stroke">\n'
        f'        <polygon points="{BLADE_POINTS}"/>\n'
        f'        <polygon points="{GUARD_LONG_POINTS}"/>\n'
        "      </g>\n"
        "    </g>\n"
        "  </g>\n"
        "</svg>\n"
    )


def build_tray_icon_svg(color_hex: str) -> str:
    """Return canonical SVG source for a monochrome Gungnir VPN tray icon."""
    return (
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="138 14 360 360">\n'
        f'  <g fill="{color_hex}">\n'
        f'    <polygon points="{BLADE_POINTS}"/>\n'
        f'    <polygon points="{GUARD_SHORT_POINTS}"/>\n'
        "  </g>\n"
        "</svg>\n"
    )


def default_icon_specs() -> list[IconSpec]:
    """Return all icon specifications managed by this generator."""
    specs = [
        IconSpec(
            name="app_icon",
            svg_rel_path="build/icons/app_icon.svg",
            ico_rel_path="app/windows/runner/resources/app_icon.ico",
            sizes=APP_ICON_SIZES,
            svg_content=build_app_icon_svg(),
        )
    ]
    for tray_name, color_hex in TRAY_COLORS.items():
        specs.append(
            IconSpec(
                name=tray_name,
                svg_rel_path=f"build/icons/{tray_name}.svg",
                ico_rel_path=f"app/assets/{tray_name}.ico",
                sizes=TRAY_ICON_SIZES,
                svg_content=build_tray_icon_svg(color_hex),
            )
        )
    return specs


def _paeth_predictor(a: int, b: int, c: int) -> int:
    p = a + b - c
    pa = abs(p - a)
    pb = abs(p - b)
    pc = abs(p - c)
    if pa <= pb and pa <= pc:
        return a
    if pb <= pc:
        return b
    return c


def decode_rgba_png(png_bytes: bytes) -> tuple[int, int, bytes]:
    """Decode an 8-bit RGBA (non-interlaced) PNG into (width, height, raw_rgba)."""
    if not png_bytes.startswith(PNG_SIGNATURE):
        raise ValueError("invalid PNG signature")

    pos = len(PNG_SIGNATURE)
    width = 0
    height = 0
    bit_depth = 0
    color_type = 0
    interlace = 0
    idat_parts: list[bytes] = []

    while pos < len(png_bytes):
        if pos + 8 > len(png_bytes):
            raise ValueError("truncated PNG chunk header")
        length, chunk_type = struct.unpack_from(">I4s", png_bytes, pos)
        pos += 8
        if pos + length + 4 > len(png_bytes):
            raise ValueError(f"truncated PNG chunk {chunk_type!r}")
        chunk_data = png_bytes[pos : pos + length]
        pos += length + 4  # skip data + CRC

        if chunk_type == b"IHDR":
            width, height, bit_depth, color_type, compression, filter_method, interlace = struct.unpack(
                ">IIBBBBB", chunk_data
            )
            if bit_depth != 8 or color_type != 6 or compression != 0 or filter_method != 0 or interlace != 0:
                raise ValueError(
                    f"unsupported PNG format: {width}x{height} depth={bit_depth} "
                    f"color={color_type} interlace={interlace}"
                )
        elif chunk_type == b"IDAT":
            idat_parts.append(chunk_data)
        elif chunk_type == b"IEND":
            break

    if width <= 0 or height <= 0 or not idat_parts:
        raise ValueError("incomplete PNG data")

    raw = zlib.decompress(b"".join(idat_parts))
    stride = width * 4
    expected = (stride + 1) * height
    if len(raw) != expected:
        raise ValueError(f"unexpected decompressed PNG size: got {len(raw)}, expected {expected}")

    out = bytearray(width * height * 4)
    prev_row = bytearray(stride)

    for y in range(height):
        row_start = y * (stride + 1)
        filter_type = raw[row_start]
        scanline = raw[row_start + 1 : row_start + 1 + stride]
        recon = bytearray(stride)

        if filter_type == 0:
            recon[:] = scanline
        elif filter_type == 1:
            for i in range(stride):
                left = recon[i - 4] if i >= 4 else 0
                recon[i] = (scanline[i] + left) & 0xFF
        elif filter_type == 2:
            for i in range(stride):
                recon[i] = (scanline[i] + prev_row[i]) & 0xFF
        elif filter_type == 3:
            for i in range(stride):
                left = recon[i - 4] if i >= 4 else 0
                up = prev_row[i]
                recon[i] = (scanline[i] + ((left + up) >> 1)) & 0xFF
        elif filter_type == 4:
            for i in range(stride):
                left = recon[i - 4] if i >= 4 else 0
                up = prev_row[i]
                up_left = prev_row[i - 4] if i >= 4 else 0
                recon[i] = (scanline[i] + _paeth_predictor(left, up, up_left)) & 0xFF
        else:
            raise ValueError(f"unsupported PNG filter type: {filter_type}")

        out[y * stride : (y + 1) * stride] = recon
        prev_row = recon

    return width, height, bytes(out)


def encode_dib_32bpp(width: int, height: int, rgba_bytes: bytes) -> bytes:
    """Encode straight 8-bit RGBA pixels into a Windows ICO 32-bit BI_RGB DIB + AND mask."""
    if len(rgba_bytes) != width * height * 4:
        raise ValueError("RGBA buffer length mismatch")

    xor_size = width * height * 4
    and_row_bytes = ((width + 31) // 32) * 4
    and_size = and_row_bytes * height

    header = struct.pack(
        "<IiiHHIIiiII",
        40,  # biSize
        width,
        height * 2,  # XOR + AND masks
        1,  # biPlanes
        32,  # biBitCount
        0,  # biCompression = BI_RGB
        xor_size + and_size,
        0,
        0,
        0,
        0,
    )

    xor_buf = bytearray(xor_size)
    and_buf = bytearray(and_size)

    for dst_row, src_y in enumerate(range(height - 1, -1, -1)):
        src_row_off = src_y * width * 4
        dst_xor_off = dst_row * width * 4
        dst_and_off = dst_row * and_row_bytes

        for x in range(width):
            p = src_row_off + x * 4
            r, g, b, a = rgba_bytes[p], rgba_bytes[p + 1], rgba_bytes[p + 2], rgba_bytes[p + 3]
            q = dst_xor_off + x * 4
            xor_buf[q] = b
            xor_buf[q + 1] = g
            xor_buf[q + 2] = r
            xor_buf[q + 3] = a
            if a == 0:
                and_buf[dst_and_off + (x >> 3)] |= 0x80 >> (x & 7)

    return header + bytes(xor_buf) + bytes(and_buf)


def build_ico_bytes(frames: list[tuple[int, bytes]]) -> bytes:
    """Assemble a Windows multi-size ICO from ordered (size, png_bytes) pairs.

    Frames >= 256 px are embedded as compressed PNG per Microsoft Learn guidelines;
    smaller frames are encoded as 32-bit RGBA DIB BMPs for universal Win32/tray support.
    """
    if not frames:
        raise ValueError("cannot build ICO without frames")

    payloads: list[tuple[int, bytes]] = []
    for size, png_bytes in frames:
        w, h, rgba = decode_rgba_png(png_bytes)
        if w != size or h != size:
            raise ValueError(f"rendered PNG size mismatch: expected {size}x{size}, got {w}x{h}")
        if size >= 256:
            payloads.append((size, png_bytes))
        else:
            payloads.append((size, encode_dib_32bpp(w, h, rgba)))

    count = len(payloads)
    offset = 6 + count * 16
    dir_entries = bytearray()
    blob_parts: list[bytes] = []

    for size, data in payloads:
        dim_byte = 0 if size >= 256 else size
        dir_entries.extend(
            struct.pack(
                "<BBBBHHII",
                dim_byte,
                dim_byte,
                0,  # colorCount
                0,  # reserved
                1,  # planes
                32,  # bitCount
                len(data),
                offset,
            )
        )
        blob_parts.append(data)
        offset += len(data)

    return struct.pack("<HHH", 0, 1, count) + bytes(dir_entries) + b"".join(blob_parts)


def verify_ico_file(ico_path: Path, expected_sizes: tuple[int, ...]) -> list[dict[str, object]]:
    """Verify ICO structure, exact size set, 32-bit RGBA depth, and non-empty alpha transparency."""
    if not ico_path.is_file():
        raise AssertionError(f"missing ICO file: {ico_path}")

    data = ico_path.read_bytes()
    if len(data) < 6:
        raise AssertionError(f"ICO file too small: {ico_path}")

    reserved, ico_type, count = struct.unpack_from("<HHH", data, 0)
    if reserved != 0 or ico_type != 1:
        raise AssertionError(f"invalid ICO header in {ico_path}: reserved={reserved}, type={ico_type}")

    if count != len(expected_sizes):
        raise AssertionError(
            f"{ico_path}: expected {len(expected_sizes)} frames {list(expected_sizes)}, found {count}"
        )

    found_sizes: list[int] = []
    report: list[dict[str, object]] = []

    for idx in range(count):
        w_b, h_b, _cc, _res, planes, bpp, size, offset = struct.unpack_from("<BBBBHHII", data, 6 + idx * 16)
        w = 256 if w_b == 0 else w_b
        h = 256 if h_b == 0 else h_b
        if w != h:
            raise AssertionError(f"{ico_path} frame {idx}: non-square dimensions {w}x{h}")
        if bpp != 32:
            raise AssertionError(f"{ico_path} frame {idx} ({w}px): expected 32 bpp, got {bpp}")
        if offset + size > len(data):
            raise AssertionError(f"{ico_path} frame {idx} ({w}px): payload out of bounds")

        payload = data[offset : offset + size]
        if payload.startswith(PNG_SIGNATURE):
            pw, ph, rgba = decode_rgba_png(payload)
            if pw != w or ph != h:
                raise AssertionError(f"{ico_path} frame {idx}: PNG dimensions {pw}x{ph} != {w}x{h}")
            fmt = "PNG"
            alphas = rgba[3::4]
            rgb_nonzero = any(rgba[i] or rgba[i + 1] or rgba[i + 2] for i in range(0, len(rgba), 4))
        else:
            if w >= 256:
                raise AssertionError(f"{ico_path} frame {idx} ({w}px): expected compressed PNG for >=256px")
            bi_size, bi_w, bi_h, bi_planes, bi_bpp, bi_comp = struct.unpack_from("<IiiHHI", payload, 0)
            if bi_size != 40 or bi_w != w or bi_h != h * 2 or bi_planes != 1 or bi_bpp != 32 or bi_comp != 0:
                raise AssertionError(
                    f"{ico_path} frame {idx} ({w}px): invalid DIB header "
                    f"({bi_size}, {bi_w}x{bi_h}, planes={bi_planes}, bpp={bi_bpp}, comp={bi_comp})"
                )
            xor_len = w * h * 4
            if len(payload) < 40 + xor_len:
                raise AssertionError(f"{ico_path} frame {idx} ({w}px): truncated DIB pixels")
            xor_data = payload[40 : 40 + xor_len]
            fmt = "BMP"
            alphas = xor_data[3::4]
            rgb_nonzero = any(xor_data[i] or xor_data[i + 1] or xor_data[i + 2] for i in range(0, len(xor_data), 4))

        min_alpha = min(alphas)
        max_alpha = max(alphas)
        if min_alpha != 0:
            raise AssertionError(
                f"{ico_path} frame {idx} ({w}px): expected transparent background pixels (alpha=0), min={min_alpha}"
            )
        if max_alpha == 0 or not rgb_nonzero:
            raise AssertionError(
                f"{ico_path} frame {idx} ({w}px): empty foreground (max_alpha={max_alpha})"
            )

        found_sizes.append(w)
        report.append(
            {
                "size": w,
                "bpp": bpp,
                "format": fmt,
                "bytes": size,
                "alpha_range": [min_alpha, max_alpha],
            }
        )

    if tuple(found_sizes) != expected_sizes:
        raise AssertionError(
            f"{ico_path}: size order mismatch: got {tuple(found_sizes)}, expected {expected_sizes}"
        )

    return report


def find_chromium_binary() -> Path | None:
    """Locate Microsoft Edge or Google Chrome executable for headless SVG rasterization."""
    candidates: list[Path] = []
    for exe_name in ("msedge.exe", "chrome.exe", "msedge", "google-chrome", "chromium"):
        resolved = shutil.which(exe_name)
        if resolved:
            candidates.append(Path(resolved))

    candidates.extend(
        [
            Path(r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe"),
            Path(r"C:\Program Files\Microsoft\Edge\Application\msedge.exe"),
            Path(r"C:\Program Files\Google\Chrome\Application\chrome.exe"),
            Path(r"C:\Program Files (x86)\Google\Chrome\Application\chrome.exe"),
        ]
    )

    for candidate in candidates:
        if candidate.is_file():
            return candidate
    return None


def _inject_svg_size(svg_content: str, size: int) -> str:
    """Set explicit width/height on root <svg> so Chromium rasterizes vectors at exact pixel size."""
    marker = "<svg "
    idx = svg_content.find(marker)
    if idx < 0:
        raise ValueError("invalid SVG: missing <svg > root")
    return f'{svg_content[:idx]}<svg width="{size}" height="{size}" {svg_content[idx + len(marker):]}'


def render_svgs_with_chromium(
    browser_exe: Path,
    tasks: list[tuple[str, int, str]],
) -> dict[tuple[str, int], bytes]:
    """Rasterize (name, size, svg_content) jobs to transparent RGBA PNG bytes via headless Chromium."""
    payload = [
        {"key": f"{name}:{size}", "name": name, "size": size, "svg": _inject_svg_size(svg, size)}
        for name, size, svg in tasks
    ]

    html_doc = f"""<!doctype html>
<html>
<head><meta charset="utf-8"><title>Gungnir Icon Renderer</title></head>
<body>
<script>
const JOBS = {json.dumps(payload)};
function renderOne(job) {{
  return new Promise((resolve, reject) => {{
    const img = new Image();
    const blob = new Blob([job.svg], {{ type: 'image/svg+xml;charset=utf-8' }});
    const url = URL.createObjectURL(blob);
    img.onload = () => {{
      try {{
        const canvas = document.createElement('canvas');
        canvas.width = job.size;
        canvas.height = job.size;
        const ctx = canvas.getContext('2d');
        ctx.clearRect(0, 0, job.size, job.size);
        ctx.drawImage(img, 0, 0, job.size, job.size);
        const dataUrl = canvas.toDataURL('image/png');
        URL.revokeObjectURL(url);
        resolve(dataUrl.split(',')[1]);
      }} catch (err) {{
        URL.revokeObjectURL(url);
        reject(err);
      }}
    }};
    img.onerror = (e) => {{
      URL.revokeObjectURL(url);
      reject(new Error('SVG load failed for ' + job.key));
    }};
    img.src = url;
  }});
}}
(async () => {{
  try {{
    const out = {{}};
    for (const job of JOBS) {{
      out[job.key] = await renderOne(job);
    }}
    await fetch('/submit', {{
      method: 'POST',
      headers: {{ 'Content-Type': 'application/json' }},
      body: JSON.stringify({{ ok: true, images: out }})
    }});
  }} catch (err) {{
    await fetch('/submit', {{
      method: 'POST',
      headers: {{ 'Content-Type': 'application/json' }},
      body: JSON.stringify({{ ok: false, error: String(err) }})
    }});
  }}
}})();
</script>
</body>
</html>
"""

    done_event = threading.Event()
    result_box: dict[str, object] = {}

    class Handler(http.server.BaseHTTPRequestHandler):
        def log_message(self, format: str, *args: object) -> None:  # noqa: A002
            return

        def do_GET(self) -> None:  # noqa: N802
            body = html_doc.encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def do_POST(self) -> None:  # noqa: N802
            if self.path != "/submit":
                self.send_response(404)
                self.end_headers()
                return
            length = int(self.headers.get("Content-Length", "0"))
            raw = self.rfile.read(length)
            result_box["data"] = json.loads(raw.decode("utf-8"))
            self.send_response(204)
            self.end_headers()
            done_event.set()

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    port = server.server_address[1]
    server_thread = threading.Thread(target=server.serve_forever, daemon=True)
    server_thread.start()

    with tempfile.TemporaryDirectory(prefix="gungnir-icon-render-") as user_data_dir:
        cmd = [
            str(browser_exe),
            "--headless=new",
            "--disable-gpu",
            "--no-first-run",
            "--no-default-browser-check",
            "--disable-extensions",
            "--disable-background-networking",
            f"--user-data-dir={user_data_dir}",
            f"http://127.0.0.1:{port}/",
        ]
        proc = subprocess.Popen(
            cmd,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        try:
            if not done_event.wait(timeout=30.0):
                raise TimeoutError("headless Chromium timed out while rasterizing SVG icons")
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=5.0)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait(timeout=5.0)
            server.shutdown()
            server.server_close()

    payload_res = result_box.get("data")
    if not isinstance(payload_res, dict) or not payload_res.get("ok"):
        raise RuntimeError(f"SVG rasterization failed: {payload_res}")

    images = payload_res["images"]
    rendered: dict[tuple[str, int], bytes] = {}
    for name, size, _svg in tasks:
        key = f"{name}:{size}"
        rendered[(name, size)] = base64.b64decode(images[key])
    return rendered


def generate_icons(root: Path, *, export_png_dir: Path | None = None, verify_only: bool = False) -> int:
    """Generate SVG sources + multi-size ICOs and verify all generated icons."""
    specs = default_icon_specs()

    if not verify_only:
        browser_exe = find_chromium_binary()
        if browser_exe is None:
            raise RuntimeError("No Chromium/Edge executable found for SVG rasterization")

        tasks: list[tuple[str, int, str]] = []
        for spec in specs:
            svg_path = root / spec.svg_rel_path
            svg_path.parent.mkdir(parents=True, exist_ok=True)
            svg_path.write_text(spec.svg_content, encoding="utf-8", newline="\n")
            for size in spec.sizes:
                tasks.append((spec.name, size, spec.svg_content))

        rendered = render_svgs_with_chromium(browser_exe, tasks)

        if export_png_dir is not None:
            export_png_dir.mkdir(parents=True, exist_ok=True)

        for spec in specs:
            frames = [(size, rendered[(spec.name, size)]) for size in spec.sizes]
            if export_png_dir is not None:
                for size, png_bytes in frames:
                    (export_png_dir / f"{spec.name}_{size}.png").write_bytes(png_bytes)

            ico_path = root / spec.ico_rel_path
            ico_path.parent.mkdir(parents=True, exist_ok=True)
            ico_path.write_bytes(build_ico_bytes(frames))

    for spec in specs:
        ico_path = root / spec.ico_rel_path
        report = verify_ico_file(ico_path, spec.sizes)
        summary = ", ".join(f"{r['size']}px({r['format']})" for r in report)
        print(f"OK: {spec.ico_rel_path} [{ico_path.stat().st_size} bytes] -> {summary}")

    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Generate and verify Gungnir VPN SVG/ICO icons.")
    parser.add_argument(
        "--root",
        type=Path,
        default=Path(__file__).resolve().parents[2],
        help="Repository root directory.",
    )
    parser.add_argument(
        "--verify-only",
        action="store_true",
        help="Only verify existing ICO files without regenerating.",
    )
    parser.add_argument(
        "--export-png-dir",
        type=Path,
        default=None,
        help="Optional directory to dump intermediate PNG frames for visual inspection.",
    )
    args = parser.parse_args(argv)
    return generate_icons(
        args.root.resolve(),
        export_png_dir=args.export_png_dir,
        verify_only=args.verify_only,
    )


if __name__ == "__main__":
    raise SystemExit(main())
