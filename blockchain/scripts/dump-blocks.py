#!/usr/bin/env python3
"""Read-only viewer for the node's flat block files (nc00000.dat, ...).

Each record is [4-byte magic "NCHN"][4-byte little-endian length][JSON block].
Usage: dump-blocks.py DIR [--height N] [--json]
"""
import argparse, glob, json, os, struct, sys

ap = argparse.ArgumentParser()
ap.add_argument("dir")
ap.add_argument("--height", type=int, help="show only this block")
ap.add_argument("--json", action="store_true", help="print full blocks as JSON, one per line")
args = ap.parse_args()

for path in sorted(glob.glob(os.path.join(args.dir, "nc*.dat"))):
    with open(path, "rb") as f:
        data = f.read()
    off = 0
    while off + 8 <= len(data):
        if data[off:off + 4] != b"NCHN":
            sys.exit(f"{path}: bad magic at offset {off}")
        (size,) = struct.unpack_from("<I", data, off + 4)
        raw = data[off + 8:off + 8 + size]
        if len(raw) < size:
            sys.exit(f"{path}: torn record at offset {off}")
        off += 8 + size
        blk = json.loads(raw)
        if args.height is not None and blk["height"] != args.height:
            continue
        if args.json:
            print(json.dumps(blk, ensure_ascii=False))
            continue
        sigs = ",".join(s["validator_id"] for s in blk["signatures"])
        print(f'#{blk["height"]} {blk["hash"][:12]} proposer={blk["proposer"]} sigs=[{sigs}]')
        receipts = {r["tx_hash"]: r for r in blk["receipts"]}
        for tx in blk["transactions"]:
            r = receipts.get(tx["hash"], {})
            codes = ",".join(r.get("codes") or [])
            print(f'    {tx["type"]} signer={tx["signer"]} tx={tx["hash"][:12]} '
                  f'{r.get("status", "?")}{" " + codes if codes else ""}')
