# Security Policy & Cryptographic Invariants

## Threat Model & Fail-Closed Guarantees
`xyz-kernel` enforces six non-negotiable security invariants verified on every commit across macOS, Linux, and Windows:

- **Zero-Trust Pre-Decompression Verification**: `.xyz` v2.0 containers verify magic bytes and constant-time outer SHA-256 *before* passing a single byte to gzip, with a hard 64 MiB decompression cap against gzip bombs.
- **Collision-Resistant Merkle Roots**: RFC 9162 length-prefixed domain-separated 2-level Merkle roots with optional Ed25519 signature provenance.
- **Golden Encryption Boundary**: Public commons stay open and content-deduplicated; personal secrets (`XYZE` / `PutPrivate`) are sealed with AES-256-GCM before touching disk. The TCP capsule sync (`WireMerkleSync`) sends plaintext and is meant only for this machine or a network you trust; the X25519 session key in `kernel/` is used for fingerprints there, not to encrypt that traffic, and the `xyz-hyper` UDP demo has no key confirmation. The `xyz-memory` vault path does not go through either of them.
- **Attenuating Capabilities**: Ed25519 UCAN delegation chains enforce strict scope & expiry attenuation with instant cascading revocation.
- **Path Containment**: Zip-Slip, null-byte, backslash, and Windows reserved-name (`CON`, `NUL`, `COM1`..`LPT9`) rejections are fuzz-tested continuously via `FuzzSanitizeCapsulePath`.
- **Zero External Dependencies**: Pure standard-library Go core + zero-crate Rust verifier eliminate third-party supply-chain risk.

## Reporting a Vulnerability
Please open a private security advisory in this repository or contact the repository owner directly. Never commit secrets, keys, or host-specific paths; run the leak audit before every push.
