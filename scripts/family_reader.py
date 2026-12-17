#!/usr/bin/env python3
"""Read a small public, unsigned, single-layer .xyz v2 family handoff offline.

Independent of the XYZ runtime. The caller must obtain the expected full root
over a separate trusted channel. This is a strict example profile, not a
general .xyz verifier. It never writes files or executes capsule content.
"""
import base64
import gzip
import hashlib
import io
import json
import re
import struct
import sys

LIMIT = 1024 * 1024


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def unique_pairs(pairs):
    obj = dict(pairs)
    require(len(pairs) == len(obj), "duplicate field")
    return obj


def u32(value):
    return struct.pack(">I", value)


def lp(value):
    raw = value.encode("utf-8")
    return u32(len(raw)) + raw


def read_capsule(path, pinned_root):
    with open(path, "rb") as f:
        raw = f.read(LIMIT + 1)
    require(40 < len(raw) <= LIMIT and raw[:8] == b"XYZ2\0\0\0\2", "frame")
    require(hashlib.sha256(raw[40:]).digest() == raw[8:40], "checksum")
    with gzip.GzipFile(fileobj=io.BytesIO(raw[40:])) as f:
        payload = f.read(LIMIT + 1)
    require(len(payload) <= LIMIT, "payload too large")
    o = json.loads(payload.decode("utf-8"), object_pairs_hook=unique_pairs)
    require(set(o) == {"format_version", "root_merkle_hex", "branch_count",
                       "blob_count", "branches", "blobs"}, "unsupported fields")
    require(o["format_version"] == "xyz-v2-universal", "version")
    require(type(o["branch_count"]) is int and o["branch_count"] == len(o["branches"]) == 1, "branches")
    b = o["branches"][0]
    require(set(b) == {"name", "author", "overlay", "whiteouts"}, "branch schema")
    require(b["name"] == "wish-sea-main" and b["whiteouts"] in (None, []), "unsupported branch")
    refs = b["overlay"]
    blobs = o["blobs"]
    require(isinstance(refs, dict) and isinstance(blobs, dict), "indexes")
    require(type(o["blob_count"]) is int and o["blob_count"] == len(blobs), "count")
    require(set(blobs) == set(refs.values()), "missing or extra blobs")
    leaf = hashlib.sha256(b"\0" + lp("xyz-branch-v2") + lp(b["name"]) + lp(b["author"]) + lp(""))
    leaf.update(u32(len(refs)))
    data = {}
    for name, digest in sorted(refs.items()):
        require(re.fullmatch(r"wish/[0-9a-f]{20}\.json|review/(summary|question)\.txt", name), "unexpected path")
        leaf.update(lp(name) + lp(digest))
        body = base64.b64decode(blobs[digest], validate=True)
        require(hashlib.sha256(body).hexdigest() == digest, "blob hash")
        text = body.decode("utf-8")
        if name.startswith("wish/"):
            wish = json.loads(text, object_pairs_hook=unique_pairs)
            require(wish["public"] is True and name == "wish/" + wish["id"] + ".json", "record")
            data[name] = wish
        else:
            data[name] = text
    leaf.update(u32(0))
    root = hashlib.sha256(b"\1" + lp("xyz-root-v2") + u32(1) + leaf.digest()).hexdigest()
    require(root == o["root_merkle_hex"] == pinned_root, "untrusted root")
    return data


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit("usage: python3 -I -S family_reader.py public.xyz TRUSTED_FULL_ROOT")
    try:
        result = read_capsule(sys.argv[1], sys.argv[2])
    except Exception as exc:
        sys.exit("refused: " + type(exc).__name__)
    print(json.dumps(result, sort_keys=True))
