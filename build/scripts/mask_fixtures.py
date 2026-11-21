"""Local CLI sanitizer for masking real VPN subscriptions into safe testdata/fixtures/ copies.

Usage:
  python build/scripts/mask_fixtures.py --input raw_sub.json --output testdata/fixtures/01-real-masked.json
  python build/scripts/mask_fixtures.py --input raw_http_404.txt --output testdata/fixtures/08-hwid-404.txt
"""

from __future__ import annotations

import argparse
import base64
import json
import re
import subprocess
import sys
from pathlib import Path
from typing import Any

REPO_ROOT = Path(__file__).resolve().parents[2]

UUID_RE = re.compile(r"\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b")
AGE_KEY_RE = re.compile(r"AGE-SECRET-KEY-(PQ-)?1[A-Z0-9]{16,}")
IPV4_RE = re.compile(r"\b(?:\d{1,3}\.){3}\d{1,3}\b")
URI_SECRET_RE = re.compile(r"(vless|vmess|trojan|ss)://([^@\s]+)@([^:/?\s]+)")
QUERY_SECRET_RE = re.compile(r"([?&](?:pbk|sid|spx|password|token)=)([^&\s#\"']+)", re.IGNORECASE)
URL_HEADER_RE = re.compile(
    r"(?im)^((?:#?\s*)(?:support-url|profile-web-page-url|sub-expire-button-link|subscription-url)\s*:\s*)(https?://\S+)"
)
HWID_HEADER_RE = re.compile(r"(?im)^((?:#?\s*)x-hwid\s*:\s*)([a-zA-Z0-9=-]{10,64})")
JSON_KEY_RE = re.compile(r'("(?:publicKey|privateKey|pbk)"\s*:\s*")([A-Za-z0-9_-]{24,})(")')

PRESERVED_IPS = {"0.0.0.0", "127.0.0.1", "255.255.255.255", "1.1.1.1", "8.8.8.8", "9.9.9.9"}


class DeterministicMasker:
    """Replaces sensitive identifiers consistently so references inside one fixture stay coherent."""

    def __init__(self, *, keep_sni: bool = False) -> None:
        self.keep_sni = keep_sni
        self._uuids: dict[str, str] = {}
        self._keys: dict[str, str] = {}
        self._sids: dict[str, str] = {}
        self._hosts: dict[str, str] = {}
        self._ips: dict[str, str] = {}

    def mask_uuid(self, value: str) -> str:
        low = value.lower()
        if low == "00000000-0000-0000-0000-000000000000":
            return low
        if low not in self._uuids:
            idx = len(self._uuids) + 1
            self._uuids[low] = f"00000000-0000-4000-8000-00000000{idx:04x}"
        return self._uuids[low]

    def mask_key(self, value: str, prefix: str = "MASKED_PBK") -> str:
        if not value or value.startswith("MASKED_"):
            return value
        if value not in self._keys:
            idx = len(self._keys) + 1
            self._keys[value] = f"{prefix}_{idx:02d}_000000000000000000000000000"
        return self._keys[value]

    def mask_sid(self, value: str) -> str:
        if not value:
            return value
        if value not in self._sids:
            idx = len(self._sids) + 1
            self._sids[value] = f"{idx:08x}"
        return self._sids[value]

    def mask_host(self, value: str, prefix: str = "node") -> str:
        if not value or value in PRESERVED_IPS or value == "localhost":
            return value
        if IPV4_RE.fullmatch(value):
            if value not in self._ips:
                octet = (len(self._ips) % 200) + 10
                self._ips[value] = f"203.0.113.{octet}"
            return self._ips[value]
        if value.endswith(".example.invalid"):
            return value
        if value not in self._hosts:
            idx = len(self._hosts) + 1
            self._hosts[value] = f"{prefix}-{idx:02d}.example.invalid"
        return self._hosts[value]

    def mask_json_node(self, node: Any, parent_key: str = "") -> Any:
        if isinstance(node, list):
            return [self.mask_json_node(item, parent_key) for item in node]
        if isinstance(node, dict):
            out: dict[str, Any] = {}
            for key, val in node.items():
                low_key = key.lower()
                if isinstance(val, str):
                    if low_key in ("id", "uuid") and UUID_RE.fullmatch(val):
                        out[key] = self.mask_uuid(val)
                    elif low_key in ("password", "token") and val:
                        out[key] = self.mask_key(val, "MASKED_SECRET")
                    elif low_key in ("publickey", "privatekey", "pbk"):
                        out[key] = self.mask_key(val, "MASKED_PBK")
                    elif low_key in ("shortid", "sid"):
                        out[key] = self.mask_sid(val)
                    elif low_key == "address" and parent_key in ("vnext", "servers", "settings", "downloadSettings"):
                        out[key] = self.mask_host(val, "node")
                    elif low_key in ("servername", "sni") and not self.keep_sni:
                        out[key] = self.mask_host(val, "sni")
                    elif low_key == "host" and parent_key in ("xhttpSettings", "wsSettings", "httpSettings") and not self.keep_sni:
                        out[key] = self.mask_host(val, "cdn")
                    else:
                        out[key] = self.mask_text(val)
                else:
                    out[key] = self.mask_json_node(val, key)
            return out
        if isinstance(node, str):
            return self.mask_text(node)
        return node

    def mask_text(self, text: str) -> str:
        result = UUID_RE.sub(lambda m: self.mask_uuid(m.group(0)), text)
        result = AGE_KEY_RE.sub(
            lambda m: f"AGE-SECRET-KEY-{m.group(1) or ''}1MASKED0000000000000000000000000000000000",
            result,
        )
        result = URI_SECRET_RE.sub(
            lambda m: f"{m.group(1)}://{self.mask_uuid(m.group(2)) if UUID_RE.fullmatch(m.group(2)) else self.mask_key(m.group(2), 'MASKED_CRED')}@{self.mask_host(m.group(3), 'node')}",
            result,
        )
        result = QUERY_SECRET_RE.sub(
            lambda m: f"{m.group(1)}{self.mask_key(m.group(2), 'MASKED_PARAM')}",
            result,
        )
        result = URL_HEADER_RE.sub(
            lambda m: f"{m.group(1)}https://panel.example.invalid/masked-link",
            result,
        )
        result = HWID_HEADER_RE.sub(lambda m: f"{m.group(1)}MASKED-HWID-0001", result)
        result = JSON_KEY_RE.sub(
            lambda m: f"{m.group(1)}{self.mask_key(m.group(2), 'MASKED_PBK')}{m.group(3)}",
            result,
        )
        return result


def mask_content(raw_text: str, *, keep_sni: bool = False) -> str:
    raw_text = raw_text.lstrip("\ufeff")
    masker = DeterministicMasker(keep_sni=keep_sni)
    stripped = raw_text.lstrip()

    # Case 1: Pure JSON array or object (Xray subscription body)
    if stripped.startswith(("[", "{")):
        try:
            parsed = json.loads(raw_text)
            masked = masker.mask_json_node(parsed)
            return json.dumps(masked, ensure_ascii=False, indent=2) + "\n"
        except json.JSONDecodeError:
            pass

    # Case 2: `#`-prefixed Happ header lines followed by JSON body
    lines = raw_text.splitlines()
    header_lines: list[str] = []
    body_start = 0
    for idx, line in enumerate(lines):
        if line.startswith("#") or not line.strip():
            header_lines.append(masker.mask_text(line))
            body_start = idx + 1
        else:
            break
    body = "\n".join(lines[body_start:])
    if body.lstrip().startswith(("[", "{")):
        try:
            parsed = json.loads(body)
            masked_body = json.dumps(masker.mask_json_node(parsed), ensure_ascii=False, indent=2)
            return "\n".join(header_lines) + ("\n" if header_lines else "") + masked_body + "\n"
        except json.JSONDecodeError:
            pass

    # Case 3: Base64-encoded share-link subscription
    compact = "".join(raw_text.split())
    if compact and len(compact) % 4 == 0 and re.fullmatch(r"[A-Za-z0-9+/=_-]+", compact):
        try:
            decoded = base64.b64decode(compact).decode("utf-8")
            if any(proto in decoded for proto in ("vless://", "vmess://", "trojan://", "ss://")):
                masked_decoded = masker.mask_text(decoded)
                return base64.b64encode(masked_decoded.encode("utf-8")).decode("ascii") + "\n"
        except Exception:
            pass

    # Case 4: Generic text / HTTP response dump / Age armored container
    return masker.mask_text(raw_text).rstrip("\n") + "\n"


def main() -> int:
    parser = argparse.ArgumentParser(description="Deterministically mask real VPN subscription fixtures.")
    parser.add_argument("--input", "-i", required=True, help="Path to raw subscription/HTTP dump file")
    parser.add_argument("--output", "-o", required=True, help="Destination path for masked fixture")
    parser.add_argument("--keep-sni", action="store_true", help="Preserve SNI/host values (default masks them)")
    args = parser.parse_args()

    src = Path(args.input).resolve()
    dst = Path(args.output).resolve()
    raw = src.read_text(encoding="utf-8", errors="replace")
    masked = mask_content(raw, keep_sni=args.keep_sni)

    dst.parent.mkdir(parents=True, exist_ok=True)
    dst.write_text(masked, encoding="utf-8", newline="\n")

    # Immediately verify output with check_secrets.py
    check = subprocess.run(
        [sys.executable, str(REPO_ROOT / "build" / "scripts" / "check_secrets.py"), str(dst)],
        cwd=str(REPO_ROOT),
        stdin=subprocess.DEVNULL,
    )
    if check.returncode != 0:
        print("[WARN] Masked output still triggered check_secrets.py — review before committing!", file=sys.stderr)
        return check.returncode
    print(f"[OK] Safely wrote masked fixture to {dst}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
