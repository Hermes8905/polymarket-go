#!/usr/bin/env bash
set -euo pipefail

python3 - <<'PY'
import json
import subprocess
import sys

mod = "github.com/Hermes8905/polymarket-go"
allowed_ts_external = (
    mod + "/ts",
    "github.com/ethereum/go-ethereum",
    "github.com/shopspring/decimal",
)
allowed_migrated_external = (
    mod + "/migrated",
    "github.com/Hermes8905/evm-go",
    "github.com/ethereum/go-ethereum",
    "github.com/shopspring/decimal",
    "github.com/gorilla/websocket",
)


def matches_prefix(path: str, prefix: str) -> bool:
    return path == prefix or path.startswith(prefix + "/")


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
for p in pkgs:
    ip = p["ImportPath"]
    imps = list(p.get("Imports", [])) + list(p.get("TestImports", [])) + list(p.get("XTestImports", []))

    if matches_prefix(ip, mod + "/ts"):
        for d in imps:
            if (
                matches_prefix(d, mod + "/migrated")
                or matches_prefix(d, "github.com/Hermes8905/evm-go")
                or matches_prefix(d, "arbitrager")
            ):
                errors.append(f"[T->FORBIDDEN] {ip} imports {d}")
                continue
            first_seg = d.split("/")[0]
            if "." in first_seg and not any(matches_prefix(d, a) for a in allowed_ts_external):
                errors.append(f"[T->UNAPPROVED_DEP] {ip} imports {d}")
    elif matches_prefix(ip, mod + "/migrated"):
        for d in imps:
            if matches_prefix(d, mod + "/ts") or matches_prefix(d, "arbitrager"):
                errors.append(f"[M->FORBIDDEN] {ip} imports {d}")
                continue
            first_seg = d.split("/")[0]
            if "." in first_seg and not any(matches_prefix(d, a) for a in allowed_migrated_external):
                errors.append(f"[M->UNAPPROVED_DEP] {ip} imports {d}")

if errors:
    print("ZONE ISOLATION VIOLATION:\n" + "\n".join(errors), file=sys.stderr)
    sys.exit(1)

print(f"OK: checked {len(pkgs)} packages, zero zone isolation violations.")
PY
