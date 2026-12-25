#!/usr/bin/env python3
"""Verify localization consistency and String Catalog coverage for Toki and TokiProxy.

Checks performed:
1. No en -> zh copy drift within App/ (same English key mapped to different Chinese strings).
2. No en -> zh copy drift within Packages/TokiProxy/Sources/.
3. Every static localization key used in App/ exists in App/Resources/Native.xcstrings,
   and every entry in Native.xcstrings defines a non-empty zh-Hant translation.
4. Every static localization key used in Packages/TokiProxy/Sources/ exists in
   Packages/TokiProxy/Sources/TokiProxy/Resources/Proxy.xcstrings, and every entry defines
   non-empty translations for all supported non-English / non-Simplified-Chinese languages.
5. TokiProxy no longer relies on mechanical Hans-Hant string transforms.
"""

from __future__ import annotations

import json
import pathlib
import re
import sys
from collections import defaultdict

ROOT = pathlib.Path(__file__).resolve().parent.parent
APP_DIR = ROOT / "App"
NATIVE_CATALOG = APP_DIR / "Resources" / "Native.xcstrings"
PROXY_SOURCES_DIR = ROOT / "Packages" / "TokiProxy" / "Sources" / "TokiProxy"
PROXY_CATALOG = PROXY_SOURCES_DIR / "Resources" / "Proxy.xcstrings"

PROXY_REQUIRED_LANGUAGES = ("zh-Hant", "ja", "ko", "es", "fr", "de", "pt", "ru", "it")

STRING_LITERAL = r'"((?:[^"\\]|\\.)*)"'
T_CALL_RE = re.compile(
    r"(?<![A-Za-z0-9_])t\(\s*" + STRING_LITERAL + r"\s*,\s*" + STRING_LITERAL + r"\s*\)",
    re.S,
)
COUNTED_CALL_RE = re.compile(r"(?<![A-Za-z0-9_])counted\(\s*" + STRING_LITERAL + r"\s*,", re.S)
NSLOCALIZED_CALL_RE = re.compile(r"(?<![A-Za-z0-9_])NSLocalizedString\(\s*" + STRING_LITERAL + r"\s*,", re.S)
PROXY_ISSUE_RE = re.compile(
    r"(?:ProxyIssue|\.init)\(\s*" + STRING_LITERAL + r"\s*,\s*" + STRING_LITERAL + r"(?:\s*,|\s*\))",
    re.S,
)
PROXY_ISSUE_SELF_RE = re.compile(
    r"(?<![A-Za-z0-9_])Self\(\s*" + STRING_LITERAL + r"\s*,\s*" + STRING_LITERAL + r"(?:\s*,|\s*\))",
    re.S,
)
LATENCY_LITERAL_RE = re.compile(r"^\d+\s*ms$")
PLACEHOLDER_RE = re.compile(r"\{[A-Za-z_][A-Za-z0-9_]*\}")


def strip_swift_comments(source: str) -> str:
    """Remove // and /* ... */ comments while preserving line numbers and string literals."""
    out: list[str] = []
    i = 0
    n = len(source)
    in_string = False

    while i < n:
        ch = source[i]
        if in_string:
            out.append(ch)
            if ch == "\\" and i + 1 < n:
                out.append(source[i + 1])
                i += 2
                continue
            if ch == '"':
                in_string = False
            i += 1
            continue

        if ch == "/" and i + 1 < n and source[i + 1] == "/":
            while i < n and source[i] != "\n":
                i += 1
            continue

        if ch == "/" and i + 1 < n and source[i + 1] == "*":
            depth = 1
            i += 2
            while i < n and depth > 0:
                if source[i] == "\n":
                    out.append("\n")
                    i += 1
                elif source[i] == "/" and i + 1 < n and source[i + 1] == "*":
                    depth += 1
                    i += 2
                elif source[i] == "*" and i + 1 < n and source[i + 1] == "/":
                    depth -= 1
                    i += 2
                else:
                    i += 1
            continue

        if ch == '"':
            in_string = True
        out.append(ch)
        i += 1

    return "".join(out)


def unescape_swift_string(raw: str) -> str:
    """Decode common Swift string literal escapes."""
    out: list[str] = []
    i = 0
    n = len(raw)
    escapes = {
        '"': '"',
        "'": "'",
        "\\": "\\",
        "n": "\n",
        "r": "\r",
        "t": "\t",
        "0": "\0",
    }
    while i < n:
        ch = raw[i]
        if ch == "\\" and i + 1 < n:
            nxt = raw[i + 1]
            if nxt in escapes:
                out.append(escapes[nxt])
                i += 2
                continue
            if nxt == "u" and i + 2 < n and raw[i + 2] == "{":
                end = raw.find("}", i + 3)
                if end != -1:
                    try:
                        out.append(chr(int(raw[i + 3 : end], 16)))
                        i = end + 1
                        continue
                    except ValueError:
                        pass
        out.append(ch)
        i += 1
    return "".join(out)


def has_interpolation(raw: str) -> bool:
    """Return True if a raw Swift string literal contains unescaped \\( interpolation."""
    i = 0
    n = len(raw)
    while i < n:
        if raw[i] == "\\":
            if i + 1 < n and raw[i + 1] == "(":
                return True
            i += 2
            continue
        i += 1
    return False


def line_number(text: str, offset: int) -> int:
    return text.count("\n", 0, offset) + 1


def scan_app_sources() -> tuple[list[tuple[str, str, str, int]], list[tuple[str, str, int]]]:
    pairs: list[tuple[str, str, str, int]] = []
    key_only: list[tuple[str, str, int]] = []

    for path in sorted(APP_DIR.rglob("*.swift")):
        rel = str(path.relative_to(ROOT))
        clean = strip_swift_comments(path.read_text(encoding="utf-8"))

        for match in T_CALL_RE.finditer(clean):
            raw_en, raw_zh = match.group(1), match.group(2)
            if has_interpolation(raw_en):
                continue
            pairs.append(
                (
                    unescape_swift_string(raw_en),
                    unescape_swift_string(raw_zh),
                    rel,
                    line_number(clean, match.start()),
                )
            )

        for pattern in (COUNTED_CALL_RE, NSLOCALIZED_CALL_RE):
            for match in pattern.finditer(clean):
                raw_key = match.group(1)
                if has_interpolation(raw_key):
                    continue
                key_only.append(
                    (
                        unescape_swift_string(raw_key),
                        rel,
                        line_number(clean, match.start()),
                    )
                )

    return pairs, key_only


def scan_proxy_sources() -> tuple[list[tuple[str, str, str, int]], list[str]]:
    pairs: list[tuple[str, str, str, int]] = []
    hans_hant_hits: list[str] = []

    for path in sorted(PROXY_SOURCES_DIR.rglob("*.swift")):
        rel = str(path.relative_to(ROOT))
        clean = strip_swift_comments(path.read_text(encoding="utf-8"))

        if "Hans-Hant" in clean:
            for idx, line in enumerate(clean.splitlines(), start=1):
                if "Hans-Hant" in line:
                    hans_hant_hits.append(f"{rel}:{idx}")

        patterns = [T_CALL_RE, PROXY_ISSUE_RE]
        if path.name == "Configuration.swift":
            patterns.append(PROXY_ISSUE_SELF_RE)

        for pattern in patterns:
            for match in pattern.finditer(clean):
                raw_en, raw_zh = match.group(1), match.group(2)
                if has_interpolation(raw_en):
                    continue
                en = unescape_swift_string(raw_en)
                zh = unescape_swift_string(raw_zh)
                if LATENCY_LITERAL_RE.match(en):
                    continue
                pairs.append((en, zh, rel, line_number(clean, match.start())))

    return pairs, hans_hant_hits


def check_drifts(scope: str, pairs: list[tuple[str, str, str, int]]) -> list[str]:
    by_en: dict[str, dict[str, list[str]]] = defaultdict(lambda: defaultdict(list))
    for en, zh, rel, ln in pairs:
        by_en[en][zh].append(f"{rel}:{ln}")

    errors: list[str] = []
    for en in sorted(by_en):
        variants = by_en[en]
        if len(variants) > 1:
            details = "; ".join(f"{zh!r} ({', '.join(locs)})" for zh, locs in sorted(variants.items()))
            errors.append(f"[{scope}] zh drift for {en!r}: {details}")
    return errors


def load_xcstrings(path: pathlib.Path) -> tuple[dict[str, dict], list[str]]:
    if not path.is_file():
        return {}, [f"Missing string catalog: {path.relative_to(ROOT)}"]
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as exc:
        return {}, [f"Invalid JSON in {path.relative_to(ROOT)}: {exc}"]

    strings = data.get("strings")
    if not isinstance(strings, dict):
        return {}, [f"Invalid xcstrings structure in {path.relative_to(ROOT)}: missing 'strings' object"]
    return strings, []


def check_catalog(
    scope: str,
    catalog_path: pathlib.Path,
    used_keys: dict[str, list[str]],
    required_languages: tuple[str, ...],
) -> tuple[int, list[str]]:
    strings, errors = load_xcstrings(catalog_path)
    if errors:
        return 0, errors

    rel_catalog = str(catalog_path.relative_to(ROOT))
    for key in sorted(used_keys):
        if key not in strings:
            locs = ", ".join(used_keys[key][:3])
            errors.append(f"[{scope}] key missing in {rel_catalog}: {key!r} (used at {locs})")

    for key in sorted(strings):
        entry = strings[key]
        localizations = entry.get("localizations") if isinstance(entry, dict) else None
        if not isinstance(localizations, dict):
            errors.append(f"[{scope}] malformed entry in {rel_catalog}: {key!r} missing localizations")
            continue
        required_placeholders = set(PLACEHOLDER_RE.findall(key))
        for lang in required_languages:
            loc = localizations.get(lang)
            value = loc.get("stringUnit", {}).get("value") if isinstance(loc, dict) else None
            if not isinstance(value, str) or not value.strip():
                errors.append(f"[{scope}] missing {lang} translation in {rel_catalog} for {key!r}")
                continue
            if required_placeholders:
                missing_placeholders = sorted(required_placeholders - set(PLACEHOLDER_RE.findall(value)))
                if missing_placeholders:
                    errors.append(
                        f"[{scope}] missing placeholder(s) {missing_placeholders} in {rel_catalog} "
                        f"for {key!r} [{lang}]"
                    )

    return len(strings), errors


def main() -> int:
    errors: list[str] = []

    app_pairs, app_key_only = scan_app_sources()
    proxy_pairs, hans_hant_hits = scan_proxy_sources()

    errors.extend(check_drifts("App", app_pairs))
    errors.extend(check_drifts("TokiProxy", proxy_pairs))

    for hit in hans_hant_hits:
        errors.append(f"[TokiProxy] mechanical Hans-Hant transform is forbidden: {hit}")

    app_used: dict[str, list[str]] = defaultdict(list)
    for en, _, rel, ln in app_pairs:
        app_used[en].append(f"{rel}:{ln}")
    for key, rel, ln in app_key_only:
        app_used[key].append(f"{rel}:{ln}")

    proxy_used: dict[str, list[str]] = defaultdict(list)
    for en, _, rel, ln in proxy_pairs:
        proxy_used[en].append(f"{rel}:{ln}")

    native_count, native_errors = check_catalog("App", NATIVE_CATALOG, app_used, ("zh-Hant",))
    proxy_count, proxy_errors = check_catalog("TokiProxy", PROXY_CATALOG, proxy_used, PROXY_REQUIRED_LANGUAGES)
    errors.extend(native_errors)
    errors.extend(proxy_errors)

    if errors:
        print(f"check_l10n failed with {len(errors)} issue(s):", file=sys.stderr)
        for err in errors:
            print(f"  - {err}", file=sys.stderr)
        return 1

    print(
        "check_l10n OK: "
        f"App ({len(app_used)} used keys, {native_count} catalog entries), "
        f"TokiProxy ({len(proxy_used)} used keys, {proxy_count} catalog entries)"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
