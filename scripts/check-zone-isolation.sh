#!/usr/bin/env bash
set -euo pipefail

python3 - <<'PY'
import json
import subprocess
import sys

mod = "github.com/Hermes8905/polymarket-go"

translated_prefixes = (
    mod + "/types",
    mod + "/bindings",
    mod + "/client",
)
extension_prefixes = (
    mod + "/extension",
)
migrated_prefixes = (
    mod + "/migrated",
)
parity_test_package = mod + "/internal/parity"

allowed_translated_external = (
    "github.com/ethereum/go-ethereum",
    "github.com/shopspring/decimal",
    "github.com/gorilla/websocket",
)
allowed_ext_migrated_external = (
    "github.com/Hermes8905/evm-go",
    "github.com/ethereum/go-ethereum",
    "github.com/shopspring/decimal",
)


def matches_prefix(path: str, prefix: str) -> bool:
    return path == prefix or path.startswith(prefix + "/")


def matches_any(path: str, prefixes: tuple[str, ...]) -> bool:
    return any(matches_prefix(path, prefix) for prefix in prefixes)


raw = subprocess.check_output(["go", "list", "-json", "./..."], text=True)
dec, idx, pkgs = json.JSONDecoder(), 0, []
while idx < len(raw):
    while idx < len(raw) and raw[idx].isspace():
        idx += 1
    if idx >= len(raw):
        break
    obj, idx = dec.raw_decode(raw, idx)
    pkgs.append(obj)

errors = []
counts = {"T": 0, "E": 0, "M": 0, "P": 0}

for p in pkgs:
    ip = p["ImportPath"]
    imps = (
        list(p.get("Imports", []))
        + list(p.get("TestImports", []))
        + list(p.get("XTestImports", []))
    )

    if matches_any(ip, translated_prefixes):
        counts["T"] += 1
        allowed = translated_prefixes + allowed_translated_external
        for d in imps:
            if (
                matches_any(d, extension_prefixes)
                or matches_any(d, migrated_prefixes)
                or matches_prefix(d, "github.com/Hermes8905/evm-go")
                or matches_prefix(d, "arbitrager")
            ):
                errors.append(f"[T->FORBIDDEN] {ip} imports {d}")
                continue
            first_seg = d.split("/")[0]
            if "." in first_seg and not matches_any(d, allowed):
                errors.append(f"[T->UNAPPROVED_DEP] {ip} imports {d}")
    elif matches_any(ip, extension_prefixes):
        counts["E"] += 1
        allowed = extension_prefixes + allowed_ext_migrated_external
        for d in imps:
            if (
                matches_any(d, translated_prefixes)
                or matches_any(d, migrated_prefixes)
                or matches_prefix(d, "arbitrager")
            ):
                errors.append(f"[E->FORBIDDEN] {ip} imports {d}")
                continue
            first_seg = d.split("/")[0]
            if "." in first_seg and not matches_any(d, allowed):
                errors.append(f"[E->UNAPPROVED_DEP] {ip} imports {d}")
    elif matches_any(ip, migrated_prefixes):
        counts["M"] += 1
        allowed = migrated_prefixes + allowed_ext_migrated_external
        for d in imps:
            if (
                matches_any(d, translated_prefixes)
                or matches_any(d, extension_prefixes)
                or matches_prefix(d, "arbitrager")
            ):
                errors.append(f"[M->FORBIDDEN] {ip} imports {d}")
                continue
            first_seg = d.split("/")[0]
            if "." in first_seg and not matches_any(d, allowed):
                errors.append(f"[M->UNAPPROVED_DEP] {ip} imports {d}")
    elif ip == parity_test_package:
        counts["P"] += 1
        if p.get("GoFiles"):
            errors.append(
                f"[PARITY->NON_TEST_FILES] {ip} must be test-only, found GoFiles={p.get('GoFiles')}"
            )
        allowed = (
            translated_prefixes
            + migrated_prefixes
            + allowed_translated_external
            + allowed_ext_migrated_external
        )
        for d in imps:
            if matches_any(d, extension_prefixes) or matches_prefix(d, "arbitrager"):
                errors.append(f"[PARITY->FORBIDDEN] {ip} imports {d}")
                continue
            first_seg = d.split("/")[0]
            if "." in first_seg and not matches_any(d, allowed):
                errors.append(f"[PARITY->UNAPPROVED_DEP] {ip} imports {d}")
    else:
        errors.append(
            f"[UNKNOWN_ZONE] {ip} is outside declared zones "
            "(types/, bindings/, client/, extension/, migrated/, internal/parity)"
        )

if errors:
    print("ZONE ISOLATION VIOLATION:\n" + "\n".join(errors), file=sys.stderr)
    sys.exit(1)

print(
    f"OK: checked {len(pkgs)} packages "
    f"(translated={counts['T']}, extension={counts['E']}, migrated={counts['M']}, parity={counts['P']}), "
    "zero zone isolation violations."
)
PY
