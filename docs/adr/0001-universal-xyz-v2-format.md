# ADR-0001: Universal `.xyz` v2.0 Self-Verifying Container Format

- **Status**: Accepted
- **Date**: 2026-12-15

## Context
Multi-agent and multi-device workflows need a single portable, OS-agnostic, language-agnostic container for living memory, Copy-on-Write (CoW) agent branches, deduplicated content-addressed blobs, and cryptographic forgetting (whiteouts). Early v1 delimiter-based Merkle hashing was vulnerable to delimiter-injection collisions (`{a:H1,b:H2}` vs `{a=H1;b:H2}`), and naive decompression before verification risked gzip-bomb OOM attacks.

## Decision
1. **40-Byte Binary Header**: `XYZ2\x00\x00\x00\x02` (8B magic) + `SHA-256(compressed_payload)` (32B), verified in constant time *before* any gzip decompression.
2. **Hard Decompression Cap**: 64 MiB `io.LimitReader` ceiling against gzip bombs.
3. **RFC 9162 Length-Prefixed 2-Level Merkle Root**: Domain-separated length-prefixed framing eliminates delimiter collisions; optional Ed25519 signature binds root provenance.
4. **4-Language Parity**: Verified bit-for-bit across Go, Python 3, zero-crate Rust, and Browser Web Crypto JS on every CI run.

## Consequences
- Any 1-bit tamper is rejected fail-closed before touching gzip or disk.
- Any human or AI agent on macOS, Linux, Windows, or browser can verify and carry `.xyz` capsules with zero third-party runtime dependencies.
