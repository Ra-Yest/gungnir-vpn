#!/usr/bin/env python3
"""Generate api/gen/l10n/reasons.ru.json and api/gen/dart/assets/reasons.ru.json from api/reasons.yaml."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

EXPECTED_REASON_CODES: tuple[str, ...] = (
    "NET_DOWN",
    "NODE_STALL_16KB",
    "DEAD_PIPE",
    "NODE_TIMEOUT",
    "DNS_FAIL",
    "SUB_FETCH_FAIL",
    "SUB_EXPIRED",
    "SUB_QUOTA",
    "SUB_STUB",
    "HWID_LIMIT",
    "CONFIG_INVALID",
    "CORE_CRASH",
    "TUN_FAIL",
    "WINTUN_MISSING",
    "PERM_VPN_DENIED",
    "REVOKED_BY_SYSTEM",
    "KILLSWITCH_ACTIVE",
    "ROLLBACK_APPLIED",
)

ALLOWED_SEVERITIES: frozenset[str] = frozenset({"InlineNotice", "ReasonCard"})


def _unquote(value: str) -> str:
    value = value.strip()
    if len(value) >= 2 and value[0] == '"' and value[-1] == '"':
        return json.loads(value)
    if len(value) >= 2 and value[0] == "'" and value[-1] == "'":
        return value[1:-1].replace("''", "'")
    return value


def parse_reasons_yaml(text: str) -> dict[str, object]:
    """Parse api/reasons.yaml using stdlib only (no PyYAML dependency)."""
    schema_version: int | None = None
    locale: str | None = None
    reasons: list[dict[str, str]] = []
    in_reasons = False
    current: dict[str, str] | None = None

    for line_no, raw_line in enumerate(text.splitlines(), start=1):
        stripped = raw_line.strip()
        if not stripped or stripped.startswith("#"):
            continue

        indent = len(raw_line) - len(raw_line.lstrip(" "))
        if indent == 0:
            if current is not None:
                reasons.append(current)
                current = None
            in_reasons = False
            if ":" not in stripped:
                raise ValueError(f"line {line_no}: expected key: value")
            key, val = stripped.split(":", 1)
            key = key.strip()
            val = val.strip()
            if key == "schemaVersion":
                schema_version = int(_unquote(val))
            elif key == "locale":
                locale = _unquote(val)
            elif key == "reasons":
                if val:
                    raise ValueError(f"line {line_no}: expected block list under reasons:")
                in_reasons = True
            else:
                raise ValueError(f"line {line_no}: unknown top-level key '{key}'")
            continue

        if not in_reasons:
            raise ValueError(f"line {line_no}: unexpected indented line outside reasons")

        if stripped.startswith("- "):
            if current is not None:
                reasons.append(current)
            current = {}
            rest = stripped[2:].strip()
            if rest:
                if ":" not in rest:
                    raise ValueError(f"line {line_no}: expected key: value after '-'")
                k, v = rest.split(":", 1)
                current[k.strip()] = _unquote(v)
        else:
            if current is None:
                raise ValueError(f"line {line_no}: expected list item '- code: ...'")
            if ":" not in stripped:
                raise ValueError(f"line {line_no}: expected key: value")
            k, v = stripped.split(":", 1)
            current[k.strip()] = _unquote(v)

    if current is not None:
        reasons.append(current)

    if schema_version is None or locale is None:
        raise ValueError("missing required schemaVersion or locale")

    return {
        "schemaVersion": schema_version,
        "locale": locale,
        "reasons": reasons,
    }


def build_reasons_payload(parsed: dict[str, object]) -> dict[str, object]:
    """Validate all 18 canonical reason codes and return normalized JSON structure."""
    raw_reasons = parsed["reasons"]
    if not isinstance(raw_reasons, list):
        raise ValueError("reasons must be a list")

    catalog: dict[str, dict[str, str]] = {}
    for entry in raw_reasons:
        if not isinstance(entry, dict):
            raise ValueError("each reason entry must be a mapping")
        code = entry.get("code", "").strip()
        title = entry.get("title", "").strip()
        hint = entry.get("hint", "").strip()
        action = entry.get("action", "").strip()
        severity = entry.get("severity", "").strip()

        if not code:
            raise ValueError("reason entry missing 'code'")
        if code in catalog:
            raise ValueError(f"duplicate reason code: {code}")
        if not title:
            raise ValueError(f"reason '{code}' missing 'title'")
        if not hint:
            raise ValueError(f"reason '{code}' missing 'hint'")
        if severity not in ALLOWED_SEVERITIES:
            raise ValueError(f"reason '{code}' has invalid severity '{severity}'")

        catalog[code] = {
            "code": code,
            "title": title,
            "hint": hint,
            "action": action,
            "severity": severity,
        }

    missing = [code for code in EXPECTED_REASON_CODES if code not in catalog]
    extra = [code for code in catalog if code not in EXPECTED_REASON_CODES]
    if missing or extra:
        raise ValueError(f"reason code mismatch: missing={missing}, extra={extra}")

    ordered_catalog = {code: catalog[code] for code in EXPECTED_REASON_CODES}
    return {
        "schemaVersion": parsed["schemaVersion"],
        "locale": parsed["locale"],
        "reasons": ordered_catalog,
    }


def generate_reasons(root: Path) -> None:
    """Read api/reasons.yaml and write both synchronized reasons.ru.json outputs."""
    src = root / "api" / "reasons.yaml"
    if not src.is_file():
        raise FileNotFoundError(f"missing source catalog: {src}")

    parsed = parse_reasons_yaml(src.read_text(encoding="utf-8"))
    payload = build_reasons_payload(parsed)
    rendered = json.dumps(payload, ensure_ascii=False, indent=2) + "\n"

    targets = (
        root / "api" / "gen" / "l10n" / "reasons.ru.json",
        root / "api" / "gen" / "dart" / "assets" / "reasons.ru.json",
    )
    for target in targets:
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(rendered, encoding="utf-8", newline="\n")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Generate reasons.ru.json from api/reasons.yaml.")
    parser.add_argument(
        "--root",
        type=Path,
        default=Path(__file__).resolve().parents[2],
        help="Repository root directory.",
    )
    args = parser.parse_args(argv)
    try:
        generate_reasons(args.root.resolve())
    except Exception as exc:  # noqa: BLE001
        print(f"ERROR: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
