# Universal `.xyz` File Format Specification (v2.0)

Status: Hardened Cross-Language Standard (`xyz-v2-universal`)  
Verified Interoperability: Go (`portable_capsule.go`) <-> Python 3 (`verify_xyz_v2.py`) byte-for-byte identical Merkle root (`e81e3324d4e2e5ec` on 40-blob reference archive).

---

## 1. Dual Physical Forms Under One Logical Protocol

To serve both portable sharing and planetary-scale live evolution without gzip bottlenecks:
- **`.xyz` Capsule (Portable Form)**: Single self-verifying file for backup, sharing, cross-OS migration (macOS / Linux / Windows / WebAssembly), and offline cold archives.
- **XYZ Live Store (Online Form)**: Sharded zero-copy `mmap` segments + checksummed WAL + 16-ary Merkle Prefix Trie for nanosecond reads, lock-free compaction, and O(log N) delta sync.

Both forms share identical content addressing (SHA-256), CoW branch semantics, whiteout rules, and Merkle root definitions.

---

## 2. Binary Framing Layout (40-Byte Header + Capped Gzip Stream)

| Byte Offset | Length | Field | Description |
| :--- | :--- | :--- | :--- |
| `0..8` | 8 bytes | `Magic` | `58 59 5A 32 00 00 00 02` (`"XYZ2\x00\x00\x00\x02"`) |
| `8..40` | 32 bytes | `OuterSHA256` | Constant-time verified `SHA-256(Payload[40..EOF))` |
| `40..EOF` | variable | `Payload` | RFC 1952 `gzip` stream, MUST NOT decompress beyond `MaxDecompressedBytes` (default 64 MiB) |

### Mandatory Pre-Decompression & Resource Rules
1. Reject if `len(file) < 40` or `Magic` does not match in constant time.
2. Reject if `SHA-256(file[40:]) != OuterSHA256` in constant time **before** passing any bytes to a `gzip` decoder.
3. Enforce a hard decompressed byte cap (`MaxDecompressedBytes = 64 MiB`) via streaming limit reader to defeat gzip bombs.

---

## 3. Collision-Free RFC-9162 2-Level Merkle Root (`root_merkle_hex`)

Every variable-length string `s` is encoded as `LP(s) = uint32_be(len(utf8(s))) || utf8(s)`, mathematically eliminating all delimiter-injection collisions (e.g., `{"a":"H1","b":"H2"}` vs `{"a=H1;b":"H2"}`).

### Level 0: Branch Leaf Hash (Domain Separator `0x00`)
For each branch `b`:
```text
BranchLeaf(b) = SHA-256(
    0x00 ||
    LP("xyz-branch-v2") ||
    LP(b.name) ||
    LP(b.author) ||
    LP(b.parent) ||
    uint32_be(len(b.overlay)) ||
        for each path in sort_utf8(keys(b.overlay)): LP(path) || LP(b.overlay[path])
    uint32_be(len(b.whiteouts)) ||
        for each wp in sort_utf8(b.whiteouts): LP(wp)
)
```

### Level 1: Capsule Root Hash (Domain Separator `0x01`)
Sort all branches ascending by `b.name` (UTF-8 byte order):
```text
RootMerkle = SHA-256(
    0x01 ||
    LP("xyz-root-v2") ||
    uint32_be(len(branches)) ||
        for each b in sorted_branches: BranchLeaf(b)
)
```
`root_merkle_hex` is the 64-character lowercase hexadecimal encoding of `RootMerkle`.

---

## 4. Zero-Trust Provenance (Ed25519 Signature, RFC 8032)

Integrity (SHA-256) alone does not prove authorship. A `.xyz` v2.0 capsule MAY carry:
- `signer_pub_hex`: 64-char hex Ed25519 public key (32 bytes)
- `sig_hex`: 128-char hex Ed25519 signature (64 bytes) over `"xyz-sig-v2|" || root_merkle_hex`

If either field is present, the reader MUST verify the Ed25519 signature fail-closed.

---

## 5. Mandatory Safety & Graph Invariants

1. **Cross-Platform Path Safety**: Every path in `overlay` and `whiteouts` MUST use `/` separators, MUST NOT contain `\`, `\x00`, empty segments, `.`, `..`, leading `/`, Windows drive prefixes (`X:`), trailing spaces/dots, or Windows reserved device names (`CON`, `PRN`, `AUX`, `NUL`, `COM1..9`, `LPT1..9`). Unpackers MUST also verify resolved paths remain strictly inside `destDir`.
2. **Branch DAG Validity**: Branch names MUST be non-empty and unique; every non-empty `parent` MUST exist in `branches`; parent chains MUST be acyclic and bounded (`MaxBranchDepth = 1024`).
3. **Logical Deletion vs Cryptographic Forgetting**:
   - `whiteouts` perform **logical masking** on inherited branch views (and omit masked paths on unpack).
   - True **cryptographic forgetting** requires per-record encryption (AES-256-GCM DEK) + irreversible key shredding + purging unreachable blobs during compaction (NIST SP 800-88 Rev.2).
4. **Blob Integrity**: Every `(hash, bytes)` in `blobs` MUST satisfy `hex(SHA-256(bytes)) == hash`, and every hash referenced by any branch `overlay` MUST exist in `blobs`.
