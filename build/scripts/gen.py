"""Deterministic code generator for api/ contracts (stdlib-only Python 3.11+)."""

from __future__ import annotations

import json
import re
from pathlib import Path
from typing import Any

REPO_ROOT = Path(__file__).resolve().parents[2]
API_DIR = REPO_ROOT / "api"
GEN_DIR = API_DIR / "gen"
ENGINE_RPC_DIR = REPO_ROOT / "engine" / "rpc"

EXPECTED_METHODS = (
    "hello",
    "state.snapshot",
    "subscription.add",
    "subscription.refresh",
    "subscription.list",
    "server.select",
    "connect",
    "disconnect",
    "settings.get",
    "settings.set",
    "speed.sparkline",
    "timeline.list",
    "route.test",
    "net.reset",
    "discord.clearCache",
    "diagnostics.export",
)

EXPECTED_EVENTS = (
    "StateChanged",
    "Speed",
    "Announce",
    "UserInfo",
    "NetChanged",
    "TimelineEvent",
)

GO_ACRONYMS = {
    "id": "ID",
    "url": "URL",
    "ip": "IP",
    "ipv6": "IPv6",
    "dns": "DNS",
    "hwid": "HWID",
    "mtu": "MTU",
    "os": "OS",
    "vpn": "VPN",
    "rpc": "RPC",
    "jsonrpc": "JSONRPC",
    "wfp": "WFP",
    "lan": "LAN",
    "dpi": "DPI",
    "xhttp": "XHTTP",
    "ru": "RU",
    "ok": "OK",
}

DART_RESERVED = {
    "default",
    "class",
    "enum",
    "switch",
    "case",
    "in",
    "is",
    "new",
    "null",
    "return",
    "this",
    "var",
    "void",
}


def parse_reasons_yaml(path: Path) -> list[dict[str, str]]:
    """Parse api/reasons.yaml deterministically without requiring third-party PyYAML."""
    text = path.read_text(encoding="utf-8")
    reasons: list[dict[str, str]] = []
    current: dict[str, str] | None = None

    for raw_line in text.splitlines():
        line = raw_line.strip()
        if not line or line.startswith("#") or line.startswith("schema_version:") or line == "reasons:":
            continue
        if line.startswith("- "):
            if current is not None:
                reasons.append(current)
            current = {}
            line = line[2:].strip()
        if current is None:
            continue
        if ":" not in line:
            continue
        key, raw_val = line.split(":", 1)
        key = key.strip()
        val = raw_val.strip()
        if len(val) >= 2 and val[0] == '"' and val[-1] == '"':
            val = json.loads(val)
        current[key] = val

    if current is not None:
        reasons.append(current)
    return reasons


def resolve_ref_name(ref: str) -> str:
    prefix = "#/$defs/"
    if not ref.startswith(prefix):
        raise ValueError(f"Unsupported $ref format: {ref}")
    return ref[len(prefix) :]


def validate_schema(schema_path: Path) -> dict[str, Any]:
    data = json.loads(schema_path.read_text(encoding="utf-8"))
    required_top = (
        "$schema",
        "x-protocol-version",
        "x-max-message-bytes",
        "x-methods",
        "x-events",
        "x-rpc-methods",
        "x-rpc-events",
        "$defs",
    )
    for key in required_top:
        if key not in data:
            raise ValueError(f"api/engine.schema.json missing required key: {key}")

    max_bytes = data.get("x-max-message-bytes", 0)
    if not isinstance(max_bytes, int) or max_bytes <= 0 or max_bytes > 262144:
        raise ValueError("x-max-message-bytes must be between 1 and 262144 (256 KiB)")

    methods = data["x-methods"]
    if tuple(methods) != EXPECTED_METHODS:
        raise ValueError(f"x-methods mismatch: expected {EXPECTED_METHODS}, got {tuple(methods)}")

    events = data["x-events"]
    if tuple(events) != EXPECTED_EVENTS:
        raise ValueError(f"x-events mismatch: expected {EXPECTED_EVENTS}, got {tuple(events)}")

    defs: dict[str, Any] = data["$defs"]
    rpc_methods: dict[str, Any] = data["x-rpc-methods"]
    for method in methods:
        if method not in rpc_methods:
            raise ValueError(f"x-rpc-methods missing mapping for method: {method}")
        entry = rpc_methods[method]
        for slot in ("params", "result"):
            ref_name = resolve_ref_name(entry[slot])
            if ref_name not in defs:
                raise ValueError(f"x-rpc-methods[{method}].{slot} references unknown $def: {ref_name}")

    rpc_events: dict[str, Any] = data["x-rpc-events"]
    for event in events:
        if event not in rpc_events:
            raise ValueError(f"x-rpc-events missing mapping for event: {event}")
        ref_name = resolve_ref_name(rpc_events[event])
        if ref_name not in defs:
            raise ValueError(f"x-rpc-events[{event}] references unknown $def: {ref_name}")

    for def_name, def_schema in defs.items():
        if def_schema.get("type") == "object":
            props = def_schema.get("properties", {})
            for prop_name, prop_schema in props.items():
                if prop_name == "rawJson":
                    raise ValueError(f"Forbidden property 'rawJson' found in $defs/{def_name}")
                if "$ref" in prop_schema:
                    target = resolve_ref_name(prop_schema["$ref"])
                    if target not in defs:
                        raise ValueError(f"$defs/{def_name}.{prop_name} references unknown $def: {target}")
                if prop_schema.get("type") == "array" and "$ref" in prop_schema.get("items", {}):
                    target = resolve_ref_name(prop_schema["items"]["$ref"])
                    if target not in defs:
                        raise ValueError(f"$defs/{def_name}.{prop_name}[] references unknown $def: {target}")

    return data


def validate_thresholds(thresholds_path: Path) -> dict[str, Any]:
    data = json.loads(thresholds_path.read_text(encoding="utf-8"))
    for profile in ("wifi", "lte", "saver"):
        if profile not in data.get("profiles", {}):
            raise ValueError(f"api/thresholds.json missing profile: {profile}")
    return data


def write_normalized(path: Path, content: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content.replace("\r\n", "\n"), encoding="utf-8", newline="\n")


def split_words(name: str) -> list[str]:
    """Split camelCase, snake_case, kebab-case, or dot.case identifier into lower-case tokens."""
    normalized = re.sub(r"[.\-_]+", " ", name)
    normalized = re.sub(r"([a-z0-9])([A-Z])", r"\1 \2", normalized)
    normalized = re.sub(r"([A-Z]+)([A-Z][a-z])", r"\1 \2", normalized)
    return [part.lower() for part in normalized.split() if part]


def to_go_ident(name: str) -> str:
    parts = split_words(name)
    out: list[str] = []
    for part in parts:
        if part in GO_ACRONYMS:
            out.append(GO_ACRONYMS[part])
        else:
            out.append(part.capitalize())
    return "".join(out)


def to_go_enum_const(type_name: str, value: str) -> str:
    if "_" in value or "-" in value or "." in value or value.islower():
        suffix = to_go_ident(value)
    else:
        suffix = value[0].upper() + value[1:]
    return f"{type_name}{suffix}"


def to_dart_camel(name: str) -> str:
    parts = split_words(name)
    if not parts:
        return name
    ident = parts[0] + "".join(p.capitalize() for p in parts[1:])
    if ident in DART_RESERVED:
        return f"{ident}Value"
    return ident


def align_go_const_block(entries: list[tuple[str, str, str]]) -> list[str]:
    """Format a gofmt-canonical const (...) block with aligned types and values."""
    if not entries:
        return []
    max_name = max(len(name) for name, _, _ in entries)
    max_type = max(len(typ) for _, typ, _ in entries)
    lines = ["const ("]
    for name, typ, val in entries:
        if typ:
            lines.append(f"\t{name.ljust(max_name)} {typ.ljust(max_type)} = {val}")
        else:
            lines.append(f"\t{name.ljust(max_name)} = {val}")
    lines.append(")")
    return lines


def align_go_struct(name: str, fields: list[tuple[str, str, str]]) -> list[str]:
    """Format a gofmt-canonical Go struct definition."""
    if not fields:
        return [f"type {name} struct{{}}"]
    max_field = max(len(f) for f, _, _ in fields)
    max_type = max(len(t) for _, t, _ in fields)
    lines = [f"type {name} struct {{"]
    for field_name, go_type, tag in fields:
        lines.append(f"\t{field_name.ljust(max_field)} {go_type.ljust(max_type)} {tag}")
    lines.append("}")
    return lines


def render_go_reasons(reasons: list[dict[str, str]], package_name: str) -> str:
    lines = [
        "// Code generated by build/scripts/gen.py from api/reasons.yaml. DO NOT EDIT.",
        "",
        f"package {package_name}",
        "",
        "type ReasonCode string",
        "",
        "type ReasonSeverity string",
        "",
    ]
    lines.extend(
        align_go_const_block(
            [
                ("ReasonSeverityCard", "ReasonSeverity", '"card"'),
                ("ReasonSeverityNotice", "ReasonSeverity", '"notice"'),
            ]
        )
    )
    lines.append("")

    const_entries: list[tuple[str, str, str]] = []
    for item in reasons:
        code = item["code"]
        const_name = "Reason" + "".join(part.capitalize() for part in code.lower().split("_"))
        const_entries.append((const_name, "ReasonCode", f'"{code}"'))
    lines.extend(align_go_const_block(const_entries))
    lines.append("")

    lines.extend(
        align_go_struct(
            "ReasonMeta",
            [
                ("Code", "ReasonCode", '`json:"code"`'),
                ("Severity", "ReasonSeverity", '`json:"severity"`'),
                ("ActionID", "string", '`json:"actionId"`'),
            ],
        )
    )
    lines.append("")

    lines.append("var AllReasonCodes = []ReasonCode{")
    for const_name, _, _ in const_entries:
        lines.append(f"\t{const_name},")
    lines.append("}")
    lines.append("")

    lines.append("var ReasonCatalog = map[ReasonCode]ReasonMeta{")
    max_key_len = max(len(const_name) for const_name, _, _ in const_entries)
    for (const_name, _, _), item in zip(const_entries, reasons):
        sev_const = "ReasonSeverityCard" if item["severity"] == "card" else "ReasonSeverityNotice"
        action_id = json.dumps(item.get("action_id", "none"))
        key_col = f"{const_name}:".ljust(max_key_len + 1)
        lines.append(
            f"\t{key_col} {{Code: {const_name}, Severity: {sev_const}, ActionID: {action_id}}},"
        )
    lines.append("}")
    lines.append("")
    lines.append("func IsValidReasonCode(code ReasonCode) bool {")
    lines.append("\t_, ok := ReasonCatalog[code]")
    lines.append("\treturn ok")
    lines.append("}")
    lines.append("")
    return "\n".join(lines)


def go_type_for_prop(
    prop_schema: dict[str, Any],
    required: bool,
    defs: dict[str, Any],
    enum_names: set[str],
) -> tuple[str, bool]:
    """Return (go_type, needs_encoding_json) for a JSON Schema property."""
    if "$ref" in prop_schema:
        ref_name = resolve_ref_name(prop_schema["$ref"])
        if ref_name in enum_names:
            return ref_name, False
        if required:
            return ref_name, False
        return f"*{ref_name}", False

    prop_type = prop_schema.get("type")
    if isinstance(prop_type, list):
        non_null = [t for t in prop_type if t != "null"]
        base = non_null[0] if non_null else "string"
        if base == "string":
            return "*string", False
        if base == "integer":
            return "*int64", False
        if base == "number":
            return "*float64", False
        if base == "boolean":
            return "*bool", False
        raise ValueError(f"Unsupported nullable type: {prop_type}")

    if prop_type == "string":
        return "string", False
    if prop_type == "integer":
        return "int64", False
    if prop_type == "number":
        return "float64", False
    if prop_type == "boolean":
        return "bool", False
    if prop_type == "object":
        return "json.RawMessage", True
    if prop_type == "array":
        elem_type, needs_json = go_type_for_prop(prop_schema["items"], True, defs, enum_names)
        return f"[]{elem_type}", needs_json

    raise ValueError(f"Unsupported schema property definition: {prop_schema}")


def has_valid_zero_with_nonzero_default(prop_schema: dict[str, Any], go_type: str) -> bool:
    """Return True when a non-pointer Go field has a non-zero schema default and its zero value is valid."""
    if go_type.startswith("*") or go_type.startswith("[]") or "default" not in prop_schema:
        return False
    default_val = prop_schema["default"]
    if go_type == "bool":
        return default_val is True
    if go_type == "string":
        if not isinstance(default_val, str) or default_val == "":
            return False
        return prop_schema.get("minLength", 0) == 0
    if go_type in ("int64", "float64"):
        if not isinstance(default_val, (int, float)) or isinstance(default_val, bool) or default_val == 0:
            return False
        minimum = prop_schema.get("minimum")
        maximum = prop_schema.get("maximum")
        if minimum is not None and 0 < minimum:
            return False
        if maximum is not None and 0 > maximum:
            return False
        return True
    return False


def render_go_types(schema: dict[str, Any], package_name: str) -> str:
    defs: dict[str, Any] = schema["$defs"]
    enum_names = {
        name for name, body in defs.items() if body.get("type") == "string" and "enum" in body
    }

    needs_encoding_json = False
    for def_schema in defs.values():
        if def_schema.get("type") != "object":
            continue
        req_set = set(def_schema.get("required", []))
        for prop_name, prop_schema in def_schema.get("properties", {}).items():
            _, uses_json = go_type_for_prop(prop_schema, prop_name in req_set, defs, enum_names)
            if uses_json:
                needs_encoding_json = True

    lines = [
        "// Code generated by build/scripts/gen.py from api/engine.schema.json. DO NOT EDIT.",
        "",
        f"package {package_name}",
        "",
    ]
    if needs_encoding_json:
        lines.append('import "encoding/json"')
        lines.append("")

    lines.extend(
        align_go_const_block(
            [
                ("ProtocolVersion", "", str(schema["x-protocol-version"])),
                ("MaxMessageBytes", "", str(schema["x-max-message-bytes"])),
                ("JSONRPCVersion", "", '"2.0"'),
            ]
        )
    )
    lines.append("")

    method_entries: list[tuple[str, str, str]] = []
    for method in schema["x-methods"]:
        const_name = "Method" + to_go_ident(method)
        method_entries.append((const_name, "string", json.dumps(method)))
    lines.extend(align_go_const_block(method_entries))
    lines.append("")

    lines.append("var AllMethods = []string{")
    for const_name, _, _ in method_entries:
        lines.append(f"\t{const_name},")
    lines.append("}")
    lines.append("")

    lines.append("func IsValidMethod(method string) bool {")
    lines.append("\tswitch method {")
    lines.append("\tcase " + ", ".join(name for name, _, _ in method_entries) + ":")
    lines.append("\t\treturn true")
    lines.append("\tdefault:")
    lines.append("\t\treturn false")
    lines.append("\t}")
    lines.append("}")
    lines.append("")

    # Emit string enums in schema order
    for def_name, def_schema in defs.items():
        if def_name not in enum_names:
            continue
        lines.append(f"type {def_name} string")
        lines.append("")
        enum_entries: list[tuple[str, str, str]] = []
        for raw_val in def_schema["enum"]:
            const_name = to_go_enum_const(def_name, raw_val)
            enum_entries.append((const_name, def_name, json.dumps(raw_val)))
        lines.extend(align_go_const_block(enum_entries))
        lines.append("")
        lines.append(f"func (v {def_name}) IsValid() bool {{")
        lines.append("\tswitch v {")
        lines.append("\tcase " + ", ".join(name for name, _, _ in enum_entries) + ":")
        lines.append("\t\treturn true")
        lines.append("\tdefault:")
        lines.append("\t\treturn false")
        lines.append("\t}")
        lines.append("}")
        lines.append("")

    # Emit structs in schema order
    for def_name, def_schema in defs.items():
        if def_schema.get("type") != "object":
            continue
        req_set = set(def_schema.get("required", []))
        fields: list[tuple[str, str, str]] = []
        for prop_name, prop_schema in def_schema.get("properties", {}).items():
            is_req = prop_name in req_set
            go_type, _ = go_type_for_prop(prop_schema, is_req, defs, enum_names)
            field_name = to_go_ident(prop_name)
            omit_empty = not is_req and not has_valid_zero_with_nonzero_default(prop_schema, go_type)
            tag_val = f"{prop_name},omitempty" if omit_empty else prop_name
            fields.append((field_name, go_type, f'`json:"{tag_val}"`'))
        lines.extend(align_go_struct(def_name, fields))
        lines.append("")

    return "\n".join(lines)


def render_dart_reasons(reasons: list[dict[str, str]]) -> str:
    lines = [
        "// GENERATED CODE - DO NOT MODIFY BY HAND.",
        "// Generated by build/scripts/gen.py from api/reasons.yaml.",
        "",
        "enum ReasonSeverity {",
        "  card('card'),",
        "  notice('notice');",
        "",
        "  const ReasonSeverity(this.value);",
        "  final String value;",
        "",
        "  static ReasonSeverity fromJson(String raw) => switch (raw) {",
        "        'card' => ReasonSeverity.card,",
        "        'notice' => ReasonSeverity.notice,",
        "        _ => throw ArgumentError.value(raw, 'raw', 'Unknown ReasonSeverity'),",
        "      };",
        "",
        "  String toJson() => value;",
        "}",
        "",
        "final class ReasonMeta {",
        "  const ReasonMeta({",
        "    required this.code,",
        "    required this.severity,",
        "    required this.actionId,",
        "  });",
        "",
        "  final String code;",
        "  final ReasonSeverity severity;",
        "  final String actionId;",
        "}",
        "",
        "abstract final class ReasonCodes {",
    ]
    camel_names: list[tuple[str, dict[str, str]]] = []
    for item in reasons:
        code = item["code"]
        parts = code.lower().split("_")
        camel = parts[0] + "".join(p.capitalize() for p in parts[1:])
        camel_names.append((camel, item))
        lines.append(f"  static const String {camel} = '{code}';")

    lines.append("")
    lines.append("  static const List<String> all = <String>[")
    for camel, _ in camel_names:
        lines.append(f"    {camel},")
    lines.append("  ];")
    lines.append("")
    lines.append("  static const Map<String, ReasonMeta> catalog = <String, ReasonMeta>{")
    for camel, item in camel_names:
        sev = "ReasonSeverity.card" if item["severity"] == "card" else "ReasonSeverity.notice"
        action_id = item.get("action_id", "none")
        lines.append(
            f"    {camel}: ReasonMeta(code: {camel}, severity: {sev}, actionId: '{action_id}'),"
        )
    lines.append("  };")
    lines.append("")
    lines.append("  static bool isValid(String code) => catalog.containsKey(code);")
    lines.append("}")
    lines.append("")
    return "\n".join(lines)


def dart_literal(value: Any, enum_type: str | None = None) -> str:
    if enum_type is not None:
        return f"{enum_type}.{to_dart_camel(str(value))}"
    if isinstance(value, bool):
        return "true" if value else "false"
    if isinstance(value, int):
        return str(value)
    if isinstance(value, str):
        escaped = value.replace("\\", "\\\\").replace("'", "\\'")
        return f"'{escaped}'"
    raise ValueError(f"Unsupported Dart default literal: {value!r}")


def dart_prop_info(
    prop_name: str,
    prop_schema: dict[str, Any],
    required: bool,
    defs: dict[str, Any],
    enum_names: set[str],
) -> dict[str, Any]:
    """Compute Dart field type, default, fromJson/toJson/equality metadata."""
    field_name = to_dart_camel(prop_name)
    has_default = "default" in prop_schema
    default_val = prop_schema.get("default")

    if "$ref" in prop_schema:
        ref_name = resolve_ref_name(prop_schema["$ref"])
        is_enum = ref_name in enum_names
        if is_enum:
            nullable = (not required) and (not has_default)
            dart_type = f"{ref_name}?" if nullable else ref_name
            default_expr = dart_literal(default_val, ref_name) if has_default else None
            if nullable:
                from_expr = (
                    f"json['{prop_name}'] == null ? null : {ref_name}.fromJson(json['{prop_name}'] as String)"
                )
                to_expr = f"{field_name}?.toJson()"
            elif has_default:
                from_expr = (
                    f"json['{prop_name}'] == null ? {default_expr} : {ref_name}.fromJson(json['{prop_name}'] as String)"
                )
                to_expr = f"{field_name}.toJson()"
            else:
                from_expr = f"{ref_name}.fromJson(json['{prop_name}'] as String)"
                to_expr = f"{field_name}.toJson()"
            return {
                "prop": prop_name,
                "name": field_name,
                "type": dart_type,
                "nullable": nullable,
                "required": required and not has_default,
                "default": default_expr,
                "fromJson": from_expr,
                "toJson": to_expr,
                "kind": "scalar",
            }
        # Object ref
        nullable = not required
        dart_type = f"{ref_name}?" if nullable else ref_name
        if nullable:
            from_expr = (
                f"json['{prop_name}'] == null ? null : "
                f"{ref_name}.fromJson(Map<String, dynamic>.from(json['{prop_name}'] as Map))"
            )
            to_expr = f"{field_name}?.toJson()"
        else:
            from_expr = f"{ref_name}.fromJson(Map<String, dynamic>.from(json['{prop_name}'] as Map))"
            to_expr = f"{field_name}.toJson()"
        return {
            "prop": prop_name,
            "name": field_name,
            "type": dart_type,
            "nullable": nullable,
            "required": required,
            "default": None,
            "fromJson": from_expr,
            "toJson": to_expr,
            "kind": "scalar",
        }

    prop_type = prop_schema.get("type")
    if isinstance(prop_type, list):
        non_null = [t for t in prop_type if t != "null"]
        base = non_null[0] if non_null else "string"
        if base == "string":
            return {
                "prop": prop_name,
                "name": field_name,
                "type": "String?",
                "nullable": True,
                "required": False,
                "default": None,
                "fromJson": f"json['{prop_name}'] as String?",
                "toJson": field_name,
                "kind": "scalar",
            }
        if base == "integer":
            return {
                "prop": prop_name,
                "name": field_name,
                "type": "int?",
                "nullable": True,
                "required": False,
                "default": None,
                "fromJson": f"(json['{prop_name}'] as num?)?.toInt()",
                "toJson": field_name,
                "kind": "scalar",
            }
        raise ValueError(f"Unsupported nullable Dart type: {prop_type}")

    if prop_type == "string":
        const_val = prop_schema.get("const")
        if const_val is not None:
            default_expr = dart_literal(const_val)
            return {
                "prop": prop_name,
                "name": field_name,
                "type": "String",
                "nullable": False,
                "required": False,
                "default": default_expr,
                "fromJson": f"(json['{prop_name}'] as String?) ?? {default_expr}",
                "toJson": field_name,
                "kind": "scalar",
            }
        nullable = (not required) and (not has_default)
        dart_type = "String?" if nullable else "String"
        default_expr = dart_literal(default_val) if has_default else None
        if nullable:
            from_expr = f"json['{prop_name}'] as String?"
        elif has_default:
            from_expr = f"(json['{prop_name}'] as String?) ?? {default_expr}"
        else:
            from_expr = f"json['{prop_name}'] as String"
        return {
            "prop": prop_name,
            "name": field_name,
            "type": dart_type,
            "nullable": nullable,
            "required": required and not has_default,
            "default": default_expr,
            "fromJson": from_expr,
            "toJson": field_name,
            "kind": "scalar",
        }

    if prop_type == "integer":
        nullable = (not required) and (not has_default)
        dart_type = "int?" if nullable else "int"
        default_expr = dart_literal(default_val) if has_default else None
        if nullable:
            from_expr = f"(json['{prop_name}'] as num?)?.toInt()"
        elif has_default:
            from_expr = f"(json['{prop_name}'] as num?)?.toInt() ?? {default_expr}"
        else:
            from_expr = f"(json['{prop_name}'] as num).toInt()"
        return {
            "prop": prop_name,
            "name": field_name,
            "type": dart_type,
            "nullable": nullable,
            "required": required and not has_default,
            "default": default_expr,
            "fromJson": from_expr,
            "toJson": field_name,
            "kind": "scalar",
        }

    if prop_type == "boolean":
        nullable = (not required) and (not has_default)
        dart_type = "bool?" if nullable else "bool"
        default_expr = dart_literal(default_val) if has_default else None
        if nullable:
            from_expr = f"json['{prop_name}'] as bool?"
        elif has_default:
            from_expr = f"(json['{prop_name}'] as bool?) ?? {default_expr}"
        else:
            from_expr = f"json['{prop_name}'] as bool"
        return {
            "prop": prop_name,
            "name": field_name,
            "type": dart_type,
            "nullable": nullable,
            "required": required and not has_default,
            "default": default_expr,
            "fromJson": from_expr,
            "toJson": field_name,
            "kind": "scalar",
        }

    if prop_type == "object":
        nullable = not required
        dart_type = "Map<String, dynamic>?" if nullable else "Map<String, dynamic>"
        if nullable:
            from_expr = (
                f"json['{prop_name}'] == null ? null : "
                f"Map<String, dynamic>.from(json['{prop_name}'] as Map)"
            )
        else:
            from_expr = f"Map<String, dynamic>.from(json['{prop_name}'] as Map)"
        return {
            "prop": prop_name,
            "name": field_name,
            "type": dart_type,
            "nullable": nullable,
            "required": required,
            "default": None,
            "fromJson": from_expr,
            "toJson": field_name,
            "kind": "map",
        }

    if prop_type == "array":
        items = prop_schema["items"]
        if "$ref" in items:
            elem = resolve_ref_name(items["$ref"])
            if elem in enum_names:
                parse_elem = f"{elem}.fromJson(e as String)"
                to_elem = "e.toJson()"
            else:
                parse_elem = f"{elem}.fromJson(Map<String, dynamic>.from(e as Map))"
                to_elem = "e.toJson()"
            from_expr = (
                f"(json['{prop_name}'] as List<dynamic>? ?? const <dynamic>[])"
                f".map((dynamic e) => {parse_elem}).toList()"
            )
            to_expr = f"{field_name}.map(({elem} e) => {to_elem}).toList()"
        elif items.get("type") == "string":
            elem = "String"
            from_expr = (
                f"(json['{prop_name}'] as List<dynamic>? ?? const <dynamic>[])"
                f".map((dynamic e) => e as String).toList()"
            )
            to_expr = field_name
        elif items.get("type") == "integer":
            elem = "int"
            from_expr = (
                f"(json['{prop_name}'] as List<dynamic>? ?? const <dynamic>[])"
                f".map((dynamic e) => (e as num).toInt()).toList()"
            )
            to_expr = field_name
        else:
            raise ValueError(f"Unsupported Dart array item schema: {items}")

        default_expr = None if required else f"const <{elem}>[]"
        return {
            "prop": prop_name,
            "name": field_name,
            "type": f"List<{elem}>",
            "nullable": False,
            "required": required,
            "default": default_expr,
            "fromJson": from_expr,
            "toJson": to_expr,
            "kind": "list",
        }

    raise ValueError(f"Unsupported Dart property schema: {prop_schema}")


def render_dart_models(schema: dict[str, Any]) -> str:
    defs: dict[str, Any] = schema["$defs"]
    enum_names = {
        name for name, body in defs.items() if body.get("type") == "string" and "enum" in body
    }

    lines = [
        "// GENERATED CODE - DO NOT MODIFY BY HAND.",
        "// Generated by build/scripts/gen.py from api/engine.schema.json.",
        "",
        "const Object _unset = Object();",
        "",
        "bool _listEquals<T>(List<T> a, List<T> b) {",
        "  if (identical(a, b)) return true;",
        "  if (a.length != b.length) return false;",
        "  for (var i = 0; i < a.length; i++) {",
        "    if (a[i] != b[i]) return false;",
        "  }",
        "  return true;",
        "}",
        "",
        "bool _mapEquals(Map<String, dynamic>? a, Map<String, dynamic>? b) {",
        "  if (identical(a, b)) return true;",
        "  if (a == null || b == null || a.length != b.length) return false;",
        "  for (final MapEntry<String, dynamic> entry in a.entries) {",
        "    if (!b.containsKey(entry.key) || b[entry.key] != entry.value) {",
        "      return false;",
        "    }",
        "  }",
        "  return true;",
        "}",
        "",
        "abstract final class IpcContract {",
        f"  static const int protocolVersion = {schema['x-protocol-version']};",
        f"  static const int maxMessageBytes = {schema['x-max-message-bytes']};",
        "  static const String jsonRpcVersion = '2.0';",
        "}",
        "",
        "abstract final class RpcMethods {",
    ]

    dart_method_names: list[str] = []
    for method in schema["x-methods"]:
        camel = to_dart_camel(method)
        dart_method_names.append(camel)
        lines.append(f"  static const String {camel} = '{method}';")

    lines.append("")
    lines.append("  static const Set<String> all = <String>{")
    for camel in dart_method_names:
        lines.append(f"    {camel},")
    lines.append("  };")
    lines.append("")
    lines.append("  static bool isValid(String method) => all.contains(method);")
    lines.append("}")
    lines.append("")

    # Emit enums
    for def_name, def_schema in defs.items():
        if def_name not in enum_names:
            continue
        lines.append(f"enum {def_name} {{")
        values = def_schema["enum"]
        for idx, raw_val in enumerate(values):
            ident = to_dart_camel(raw_val)
            term = ";" if idx == len(values) - 1 else ","
            lines.append(f"  {ident}('{raw_val}'){term}")
        lines.append("")
        lines.append(f"  const {def_name}(this.value);")
        lines.append("  final String value;")
        lines.append("")
        lines.append(f"  static {def_name} fromJson(String raw) => switch (raw) {{")
        for raw_val in values:
            ident = to_dart_camel(raw_val)
            lines.append(f"        '{raw_val}' => {def_name}.{ident},")
        lines.append(
            f"        _ => throw ArgumentError.value(raw, 'raw', 'Unknown {def_name}'),"
        )
        lines.append("      };")
        lines.append("")
        lines.append("  String toJson() => value;")
        lines.append("}")
        lines.append("")

    # Emit immutable data classes
    for def_name, def_schema in defs.items():
        if def_schema.get("type") != "object":
            continue
        props = def_schema.get("properties", {})
        req_set = set(def_schema.get("required", []))
        fields = [
            dart_prop_info(prop_name, prop_schema, prop_name in req_set, defs, enum_names)
            for prop_name, prop_schema in props.items()
        ]

        lines.append(f"final class {def_name} {{")
        if not fields:
            lines.append(f"  const {def_name}();")
            lines.append("")
            lines.append(
                f"  factory {def_name}.fromJson(Map<String, dynamic> json) => const {def_name}();"
            )
            lines.append("")
            lines.append("  Map<String, dynamic> toJson() => const <String, dynamic>{};")
            lines.append("")
            lines.append(f"  {def_name} copyWith() => const {def_name}();")
            lines.append("")
            lines.append("  @override")
            lines.append(f"  bool operator ==(Object other) => other is {def_name};")
            lines.append("")
            lines.append("  @override")
            lines.append(f"  int get hashCode => '{def_name}'.hashCode;")
            lines.append("")
            lines.append("  @override")
            lines.append(f"  String toString() => '{def_name}()';")
            lines.append("}")
            lines.append("")
            continue

        # Constructor
        lines.append(f"  const {def_name}({{")
        for f in fields:
            if f["required"]:
                lines.append(f"    required this.{f['name']},")
            elif f["default"] is not None:
                lines.append(f"    this.{f['name']} = {f['default']},")
            else:
                lines.append(f"    this.{f['name']},")
        lines.append("  });")
        lines.append("")

        # Fields
        for f in fields:
            lines.append(f"  final {f['type']} {f['name']};")
        lines.append("")

        # fromJson
        lines.append(f"  factory {def_name}.fromJson(Map<String, dynamic> json) {{")
        lines.append(f"    return {def_name}(")
        for f in fields:
            lines.append(f"      {f['name']}: {f['fromJson']},")
        lines.append("    );")
        lines.append("  }")
        lines.append("")

        # toJson
        lines.append("  Map<String, dynamic> toJson() {")
        lines.append("    return <String, dynamic>{")
        for f in fields:
            if f["nullable"]:
                lines.append(f"      if ({f['name']} != null) '{f['prop']}': {f['toJson']},")
            else:
                lines.append(f"      '{f['prop']}': {f['toJson']},")
        lines.append("    };")
        lines.append("  }")
        lines.append("")

        # copyWith
        lines.append(f"  {def_name} copyWith({{")
        for f in fields:
            if f["nullable"]:
                lines.append(f"    Object? {f['name']} = _unset,")
            else:
                lines.append(f"    {f['type']}? {f['name']},")
        lines.append("  }) {")
        lines.append(f"    return {def_name}(")
        for f in fields:
            if f["nullable"]:
                lines.append(
                    f"      {f['name']}: identical({f['name']}, _unset) ? this.{f['name']} : {f['name']} as {f['type']},"
                )
            else:
                lines.append(f"      {f['name']}: {f['name']} ?? this.{f['name']},")
        lines.append("    );")
        lines.append("  }")
        lines.append("")

        # operator ==
        lines.append("  @override")
        lines.append("  bool operator ==(Object other) {")
        lines.append(f"    if (identical(this, other)) return true;")
        lines.append(f"    return other is {def_name}")
        for f in fields:
            if f["kind"] == "list":
                lines.append(f"        && _listEquals({f['name']}, other.{f['name']})")
            elif f["kind"] == "map":
                lines.append(f"        && _mapEquals({f['name']}, other.{f['name']})")
            else:
                lines.append(f"        && {f['name']} == other.{f['name']}")
        lines[-1] += ";"
        lines.append("  }")
        lines.append("")

        # hashCode
        lines.append("  @override")
        lines.append("  int get hashCode => Object.hashAll(<Object?>[")
        for f in fields:
            if f["kind"] == "list":
                lines.append(f"        Object.hashAll({f['name']}),")
            elif f["kind"] == "map":
                if f["nullable"]:
                    lines.append(
                        f"        {f['name']} == null ? null : Object.hashAllUnordered({f['name']}!.entries.map((MapEntry<String, dynamic> e) => Object.hash(e.key, e.value))),",
                    )
                else:
                    lines.append(
                        f"        Object.hashAllUnordered({f['name']}.entries.map((MapEntry<String, dynamic> e) => Object.hash(e.key, e.value))),",
                    )
            else:
                lines.append(f"        {f['name']},")
        lines.append("      ]);")
        lines.append("")

        # toString
        summary = ", ".join(f"{f['name']}: ${f['name']}" for f in fields)
        lines.append("  @override")
        lines.append(f"  String toString() => '{def_name}({summary})';")
        lines.append("}")
        lines.append("")

    return "\n".join(lines)


def generate_reasons_outputs(reasons: list[dict[str, str]]) -> None:
    if not reasons:
        raise ValueError("api/reasons.yaml contains no reason entries")
    seen_codes: set[str] = set()
    ru_map: dict[str, dict[str, str]] = {}
    en_map: dict[str, dict[str, str]] = {}

    for item in reasons:
        code = item.get("code", "").strip()
        if not code:
            raise ValueError("Reason entry missing 'code'")
        if code in seen_codes:
            raise ValueError(f"Duplicate reason code: {code}")
        seen_codes.add(code)
        severity = item.get("severity", "").strip()
        if severity not in ("card", "notice"):
            raise ValueError(f"Reason {code} has invalid severity: {severity!r}")
        action_id = item.get("action_id", "none").strip()
        for req_field in ("ru_title", "ru_hint", "en_title", "en_hint"):
            if not item.get(req_field, "").strip():
                raise ValueError(f"Reason {code} missing required field: {req_field}")
        ru_map[code] = {
            "severity": severity,
            "actionId": action_id,
            "title": item["ru_title"],
            "hint": item["ru_hint"],
            "actionLabel": item.get("ru_action", ""),
        }
        en_map[code] = {
            "severity": severity,
            "actionId": action_id,
            "title": item["en_title"],
            "hint": item["en_hint"],
            "actionLabel": item.get("en_action", ""),
        }

    write_normalized(
        GEN_DIR / "l10n" / "reasons.ru.json",
        json.dumps(ru_map, ensure_ascii=False, indent=2) + "\n",
    )
    write_normalized(
        GEN_DIR / "l10n" / "reasons.en.json",
        json.dumps(en_map, ensure_ascii=False, indent=2) + "\n",
    )
    write_normalized(GEN_DIR / "go" / "reasons_gen.go", render_go_reasons(reasons, "apigen"))
    write_normalized(ENGINE_RPC_DIR / "reasons_gen.go", render_go_reasons(reasons, "rpc"))
    write_normalized(GEN_DIR / "dart" / "reasons_gen.dart", render_dart_reasons(reasons))


def generate_schema_outputs(schema: dict[str, Any]) -> None:
    write_normalized(GEN_DIR / "go" / "types_gen.go", render_go_types(schema, "apigen"))
    write_normalized(ENGINE_RPC_DIR / "types_gen.go", render_go_types(schema, "rpc"))
    write_normalized(GEN_DIR / "dart" / "models_gen.dart", render_dart_models(schema))


def main() -> int:
    schema = validate_schema(API_DIR / "engine.schema.json")
    validate_thresholds(API_DIR / "thresholds.json")
    reasons = parse_reasons_yaml(API_DIR / "reasons.yaml")
    generate_reasons_outputs(reasons)
    generate_schema_outputs(schema)
    print(
        f"[gen] Validated schema ({len(schema['x-methods'])} methods, {len(schema['x-events'])} events, "
        f"{len(schema['$defs'])} defs) and generated Go/Dart/l10n artifacts for {len(reasons)} reason codes."
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
