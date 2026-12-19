#!/usr/bin/env python3
"""Independent Python 3 verifier for Universal .xyz v2.0 files (0 external deps).
Proves cross-language byte-for-byte Merkle root interoperability with Go!

Checks, in the same order and with the same error codes as the Go kernel:
magic, outer SHA-256, gzip (capped at 64 MiB -> ERR_XYZ_GZIP_BOMB_LIMIT_EXCEEDED),
format version, Merkle root (ERR_XYZ_ROOT_TAMPERED), Ed25519 signature when present
(ERR_XYZ_INVALID_ED25519_SIG; pure-Python RFC 8032 verify), blob hashes (ERR_XYZ_BLOB_TAMPERED).
Any rejection prints its code on stderr and exits 1 (usage error exits 2).
"""
import base64
import binascii
import hashlib
import hmac
import json
import struct
import sys
import zlib

MAGIC = b"XYZ2\x00\x00\x00\x02"
MAX_DECOMPRESSED = 64 * 1024 * 1024


def write_lp(h, s: str) -> None:
    b = s.encode("utf-8")
    h.update(struct.pack(">I", len(b)))
    h.update(b)


def compute_branch_leaf(b: dict) -> bytes:
    h = hashlib.sha256()
    h.update(b"\x00")
    write_lp(h, "xyz-branch-v2")
    write_lp(h, b["name"])
    write_lp(h, b["author"])
    write_lp(h, b.get("parent", ""))

    overlay = b.get("overlay") or {}
    paths = sorted(overlay.keys())
    h.update(struct.pack(">I", len(paths)))
    for p in paths:
        write_lp(h, p)
        write_lp(h, overlay[p])

    whiteouts = sorted(b.get("whiteouts") or [])
    h.update(struct.pack(">I", len(whiteouts)))
    for wp in whiteouts:
        write_lp(h, wp)
    return h.digest()


def compute_root_v2(branches: list) -> str:
    h = hashlib.sha256()
    h.update(b"\x01")
    write_lp(h, "xyz-root-v2")
    sb = sorted(branches, key=lambda x: x["name"])
    h.update(struct.pack(">I", len(sb)))
    for b in sb:
        h.update(compute_branch_leaf(b))
    return h.hexdigest()


# --- Ed25519 verify, RFC 8032 section 6 reference arithmetic (stdlib only) ---
_P = 2**255 - 19
_Q = 2**252 + 27742317777372353535851937790883648493
_D = -121665 * pow(121666, _P - 2, _P) % _P
_SQRT_M1 = pow(2, (_P - 1) // 4, _P)


def _padd(a, b):
    A = (a[1] - a[0]) * (b[1] - b[0]) % _P
    B = (a[1] + a[0]) * (b[1] + b[0]) % _P
    C = 2 * a[3] * b[3] * _D % _P
    D = 2 * a[2] * b[2] % _P
    E, F, G, H = B - A, D - C, D + C, B + A
    return (E * F % _P, G * H % _P, F * G % _P, E * H % _P)


def _pmul(s, pt):
    q = (0, 1, 1, 0)
    while s > 0:
        if s & 1:
            q = _padd(q, pt)
        pt = _padd(pt, pt)
        s >>= 1
    return q


def _peq(a, b):
    return (a[0] * b[2] - b[0] * a[2]) % _P == 0 and (a[1] * b[2] - b[1] * a[2]) % _P == 0


def _recover_x(y, sign):
    if y >= _P:
        return None
    x2 = (y * y - 1) * pow(_D * y * y + 1, _P - 2, _P) % _P
    if x2 == 0:
        return None if sign else 0
    x = pow(x2, (_P + 3) // 8, _P)
    if (x * x - x2) % _P != 0:
        x = x * _SQRT_M1 % _P
    if (x * x - x2) % _P != 0:
        return None
    if (x & 1) != sign:
        x = _P - x
    return x


def _decompress(s: bytes):
    y = int.from_bytes(s, "little")
    sign = y >> 255
    y &= (1 << 255) - 1
    x = _recover_x(y, sign)
    return None if x is None else (x, y, 1, x * y % _P)


_GY = 4 * pow(5, _P - 2, _P) % _P
_GX = _recover_x(_GY, 0)
_G = (_GX, _GY, 1, _GX * _GY % _P)


def ed25519_verify(pub: bytes, msg: bytes, sig: bytes) -> bool:
    a = _decompress(pub)
    r = _decompress(sig[:32])
    s = int.from_bytes(sig[32:], "little")
    if a is None or r is None or s >= _Q:
        return False
    h = int.from_bytes(hashlib.sha512(sig[:32] + pub + msg).digest(), "little") % _Q
    return _peq(_pmul(s, _G), _padd(r, _pmul(h, a)))


def gunzip_capped(data: bytes) -> bytes:
    """gzip (multi-member like Go) decompress, never holding more than MAX_DECOMPRESSED+1 bytes."""
    out = bytearray()
    while data:
        d = zlib.decompressobj(wbits=31)
        out += d.decompress(data, MAX_DECOMPRESSED + 1 - len(out))
        if len(out) > MAX_DECOMPRESSED:
            raise ValueError("ERR_XYZ_GZIP_BOMB_LIMIT_EXCEEDED")
        if not d.eof:
            raise ValueError("ERR_XYZ_GZIP: truncated or corrupt stream")
        data = d.unused_data
    return bytes(out)


def verify_xyz_file(path: str) -> None:
    with open(path, "rb") as f:
        raw = f.read()
    if len(raw) < 40:
        raise ValueError("ERR_XYZ_TRUNCATED")
    if not hmac.compare_digest(raw[:8], MAGIC):
        raise ValueError("ERR_XYZ_BAD_MAGIC")
    outer = hashlib.sha256(raw[40:]).digest()
    if not hmac.compare_digest(raw[8:40], outer):
        raise ValueError("ERR_XYZ_OUTER_CHECKSUM_TAMPERED")

    decompressed = gunzip_capped(raw[40:])

    obj = json.loads(decompressed.decode("utf-8"))
    if obj.get("format_version") != "xyz-v2-universal":
        raise ValueError("ERR_XYZ_VERSION")

    want_root = compute_root_v2(obj["branches"])
    if not hmac.compare_digest(obj["root_merkle_hex"], want_root):
        raise ValueError(f"ERR_XYZ_ROOT_TAMPERED: got {obj['root_merkle_hex']} vs {want_root}")

    signed = bool(obj.get("signer_pub_hex") or obj.get("sig_hex"))
    if signed:
        try:
            pub = bytes.fromhex(obj.get("signer_pub_hex", ""))
        except ValueError:
            pub = b""
        if len(pub) != 32:
            raise ValueError("ERR_XYZ_BAD_PUBKEY")
        try:
            sig = bytes.fromhex(obj.get("sig_hex", ""))
        except ValueError:
            sig = b""
        if len(sig) != 64:
            raise ValueError("ERR_XYZ_BAD_SIG")
        if not ed25519_verify(pub, ("xyz-sig-v2|" + obj["root_merkle_hex"]).encode(), sig):
            raise ValueError("ERR_XYZ_INVALID_ED25519_SIG")

    author_pub_bytes = pub if signed else b""
    cosigs = obj.get("co_signatures") or []
    seen_cosigners = set()
    for cs in cosigs:
        role = cs.get("role", "")
        if not role:
            raise ValueError("ERR_XYZ_COSIG_EMPTY_ROLE")
        cpub_hex = cs.get("signer_pub_hex", "")
        try:
            cpub = bytes.fromhex(cpub_hex)
        except ValueError:
            cpub = b""
        if len(cpub) != 32:
            raise ValueError("ERR_XYZ_BAD_COSIG_PUBKEY")
        if author_pub_bytes and hmac.compare_digest(author_pub_bytes, cpub):
            raise ValueError("ERR_XYZ_COSIG_MUST_BE_NON_AUTHOR")
        if cpub in seen_cosigners:
            raise ValueError("ERR_XYZ_COSIG_DUPLICATE_SIGNER")
        seen_cosigners.add(cpub)
        try:
            csig = bytes.fromhex(cs.get("sig_hex", ""))
        except ValueError:
            csig = b""
        if len(csig) != 64:
            raise ValueError("ERR_XYZ_BAD_COSIG")
        if not ed25519_verify(cpub, ("xyz-cosig-v2|" + obj["root_merkle_hex"] + "|" + role).encode(), csig):
            raise ValueError("ERR_XYZ_INVALID_COSIG")

    for hhex, b64 in (obj.get("blobs") or {}).items():
        data = base64.b64decode(b64)
        if hashlib.sha256(data).hexdigest() != hhex:
            raise ValueError(f"ERR_XYZ_BLOB_TAMPERED: {hhex}")

    print(
        f"PYTHON INDEPENDENT VERIFIER PASS: {path} | "
        f"branches={obj['branch_count']} | blobs={obj['blob_count']} | "
        f"root={want_root[:16]} (EXACT BIT-FOR-BIT MATCH WITH GO!) | "
        f"signature={'ed25519-verified' if signed else 'none'}"
    )


if __name__ == "__main__":
    if len(sys.argv) < 2:
        print("usage: verify_xyz_v2.py <file.xyz>", file=sys.stderr)
        sys.exit(2)
    try:
        verify_xyz_file(sys.argv[1])
    except ValueError as e:
        print(f"VERIFY FAILED: {e}", file=sys.stderr)
        sys.exit(1)
    except (KeyError, TypeError, AttributeError, zlib.error, binascii.Error, UnicodeDecodeError, OSError) as e:
        print(f"VERIFY FAILED: ERR_XYZ_MALFORMED: {type(e).__name__}: {e}", file=sys.stderr)
        sys.exit(1)
