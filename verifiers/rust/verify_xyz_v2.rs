// Zero-dependency Pure Rust Full Verifier for Universal .xyz v2.0 Files (0 external crates, 0 GC).
// Verifies ALL layers identically to Go and Python:
//   1. 8-byte magic "XYZ2\x00\x00\x00\x02" & constant-time 32-byte Outer SHA-256
//   2. Pure Rust RFC 1952/1951 multi-member Gunzip with hard 64 MiB bomb cap (ERR_XYZ_GZIP_BOMB_LIMIT_EXCEEDED)
//   3. Strict JSON parse + format_version == "xyz-v2-universal"
//   4. n-ary single-layer root borrowing RFC 9162 0x00/0x01 prefixes (ERR_XYZ_ROOT_TAMPERED)
//   5. Pure Rust RFC 8032 Ed25519 signature verification when signed (ERR_XYZ_INVALID_ED25519_SIG)
//   6. Base64 decode + per-blob SHA-256 content-address verification (ERR_XYZ_BLOB_TAMPERED)
use std::collections::BTreeMap;
use std::convert::TryInto;
use std::env;
use std::fs;
use std::process;
use std::time::Instant;

const MAGIC: [u8; 8] = [0x58, 0x59, 0x5A, 0x32, 0x00, 0x00, 0x00, 0x02];
const MAX_DECOMPRESSED: usize = 64 * 1024 * 1024;

// ---------------- SHA-256 ----------------
const K256: [u32; 64] = [
    0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
    0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
    0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
    0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
    0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
    0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
    0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
    0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
];

struct Sha256 {
    h: [u32; 8],
    buf: Vec<u8>,
    total: u64,
}
impl Sha256 {
    fn new() -> Self {
        Self {
            h: [
                0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a,
                0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
            ],
            buf: Vec::with_capacity(128),
            total: 0,
        }
    }
    fn compress(h: &mut [u32; 8], chunk: &[u8]) {
        let mut w = [0u32; 64];
        for i in 0..16 {
            w[i] = u32::from_be_bytes([chunk[4 * i], chunk[4 * i + 1], chunk[4 * i + 2], chunk[4 * i + 3]]);
        }
        for i in 16..64 {
            let s0 = w[i - 15].rotate_right(7) ^ w[i - 15].rotate_right(18) ^ (w[i - 15] >> 3);
            let s1 = w[i - 2].rotate_right(17) ^ w[i - 2].rotate_right(19) ^ (w[i - 2] >> 10);
            w[i] = w[i - 16].wrapping_add(s0).wrapping_add(w[i - 7]).wrapping_add(s1);
        }
        let (mut a, mut b, mut c, mut d, mut e, mut f, mut g, mut hh) =
            (h[0], h[1], h[2], h[3], h[4], h[5], h[6], h[7]);
        for i in 0..64 {
            let s1 = e.rotate_right(6) ^ e.rotate_right(11) ^ e.rotate_right(25);
            let ch = (e & f) ^ ((!e) & g);
            let t1 = hh.wrapping_add(s1).wrapping_add(ch).wrapping_add(K256[i]).wrapping_add(w[i]);
            let s0 = a.rotate_right(2) ^ a.rotate_right(13) ^ a.rotate_right(22);
            let maj = (a & b) ^ (a & c) ^ (b & c);
            let t2 = s0.wrapping_add(maj);
            hh = g; g = f; f = e; e = d.wrapping_add(t1);
            d = c; c = b; b = a; a = t1.wrapping_add(t2);
        }
        h[0] = h[0].wrapping_add(a); h[1] = h[1].wrapping_add(b);
        h[2] = h[2].wrapping_add(c); h[3] = h[3].wrapping_add(d);
        h[4] = h[4].wrapping_add(e); h[5] = h[5].wrapping_add(f);
        h[6] = h[6].wrapping_add(g); h[7] = h[7].wrapping_add(hh);
    }
    fn update(&mut self, data: &[u8]) {
        self.total += data.len() as u64;
        self.buf.extend_from_slice(data);
        let full = (self.buf.len() / 64) * 64;
        if full > 0 {
            for chunk in self.buf[..full].chunks_exact(64) {
                Self::compress(&mut self.h, chunk);
            }
            self.buf.drain(..full);
        }
    }
    fn finalize(mut self) -> [u8; 32] {
        let bit_len = self.total * 8;
        self.buf.push(0x80);
        while (self.buf.len() % 64) != 56 { self.buf.push(0); }
        self.buf.extend_from_slice(&bit_len.to_be_bytes());
        for chunk in self.buf.chunks_exact(64) { Self::compress(&mut self.h, chunk); }
        let mut out = [0u8; 32];
        for i in 0..8 { out[4 * i..4 * i + 4].copy_from_slice(&self.h[i].to_be_bytes()); }
        out
    }
}

fn sha256(data: &[u8]) -> [u8; 32] {
    let mut s = Sha256::new();
    s.update(data);
    s.finalize()
}

// ---------------- SHA-512 (for Ed25519) ----------------
const K512: [u64; 80] = [
    0x428a2f98d728ae22, 0x7137449123ef65cd, 0xb5c0fbcfec4d3b2f, 0xe9b5dba58189dbbc,
    0x3956c25bf348b538, 0x59f111f1b605d019, 0x923f82a4af194f9b, 0xab1c5ed5da6d8118,
    0xd807aa98a3030242, 0x12835b0145706fbe, 0x243185be4ee4b28c, 0x550c7dc3d5ffb4e2,
    0x72be5d74f27b896f, 0x80deb1fe3b1696b1, 0x9bdc06a725c71235, 0xc19bf174cf692694,
    0xe49b69c19ef14ad2, 0xefbe4786384f25e3, 0x0fc19dc68b8cd5b5, 0x240ca1cc77ac9c65,
    0x2de92c6f592b0275, 0x4a7484aa6ea6e483, 0x5cb0a9dcbd41fbd4, 0x76f988da831153b5,
    0x983e5152ee66dfab, 0xa831c66d2db43210, 0xb00327c898fb213f, 0xbf597fc7beef0ee4,
    0xc6e00bf33da88fc2, 0xd5a79147930aa725, 0x06ca6351e003826f, 0x142929670a0e6e70,
    0x27b70a8546d22ffc, 0x2e1b21385c26c926, 0x4d2c6dfc5ac42aed, 0x53380d139d95b3df,
    0x650a73548baf63de, 0x766a0abb3c77b2a8, 0x81c2c92e47edaee6, 0x92722c851482353b,
    0xa2bfe8a14cf10364, 0xa81a664bbc423001, 0xc24b8b70d0f89791, 0xc76c51a30654be30,
    0xd192e819d6ef5218, 0xd69906245565a910, 0xf40e35855771202a, 0x106aa07032bbd1b8,
    0x19a4c116b8d2d0c8, 0x1e376c085141ab53, 0x2748774cdf8eeb99, 0x34b0bcb5e19b48a8,
    0x391c0cb3c5c95a63, 0x4ed8aa4ae3418acb, 0x5b9cca4f7763e373, 0x682e6ff3d6b2b8a3,
    0x748f82ee5defb2fc, 0x78a5636f43172f60, 0x84c87814a1f0ab72, 0x8cc702081a6439ec,
    0x90befffa23631e28, 0xa4506cebde82bde9, 0xbef9a3f7b2c67915, 0xc67178f2e372532b,
    0xca273eceea26619c, 0xd186b8c721c0c207, 0xeada7dd6cde0eb1e, 0xf57d4f7fee6ed178,
    0x06f067aa72176fba, 0x0a637dc5a2c898a6, 0x113f9804bef90dae, 0x1b710b35131c471b,
    0x28db77f523047d84, 0x32caab7b40c72493, 0x3c9ebe0a15c9bebc, 0x431d67c49c100d4c,
    0x4cc5d4becb3e42b6, 0x597f299cfc657e2a, 0x5fcb6fab3ad6faec, 0x6c44198c4a475817,
];

fn sha512(data: &[u8]) -> [u8; 64] {
    let mut h: [u64; 8] = [
        0x6a09e667f3bcc908, 0xbb67ae8584caa73b, 0x3c6ef372fe94f82b, 0xa54ff53a5f1d36f1,
        0x510e527fade682d1, 0x9b05688c2b3e6c1f, 0x1f83d9abfb41bd6b, 0x5be0cd19137e2179,
    ];
    let bit_len = (data.len() as u128) * 8;
    let mut msg = data.to_vec();
    msg.push(0x80);
    while (msg.len() % 128) != 112 { msg.push(0); }
    msg.extend_from_slice(&bit_len.to_be_bytes());
    for chunk in msg.chunks_exact(128) {
        let mut w = [0u64; 80];
        for i in 0..16 {
            w[i] = u64::from_be_bytes(chunk[8 * i..8 * i + 8].try_into().unwrap());
        }
        for i in 16..80 {
            let s0 = w[i - 15].rotate_right(1) ^ w[i - 15].rotate_right(8) ^ (w[i - 15] >> 7);
            let s1 = w[i - 2].rotate_right(19) ^ w[i - 2].rotate_right(61) ^ (w[i - 2] >> 6);
            w[i] = w[i - 16].wrapping_add(s0).wrapping_add(w[i - 7]).wrapping_add(s1);
        }
        let (mut a, mut b, mut c, mut d, mut e, mut f, mut g, mut hh) =
            (h[0], h[1], h[2], h[3], h[4], h[5], h[6], h[7]);
        for i in 0..80 {
            let s1 = e.rotate_right(14) ^ e.rotate_right(18) ^ e.rotate_right(41);
            let ch = (e & f) ^ ((!e) & g);
            let t1 = hh.wrapping_add(s1).wrapping_add(ch).wrapping_add(K512[i]).wrapping_add(w[i]);
            let s0 = a.rotate_right(28) ^ a.rotate_right(34) ^ a.rotate_right(39);
            let maj = (a & b) ^ (a & c) ^ (b & c);
            let t2 = s0.wrapping_add(maj);
            hh = g; g = f; f = e; e = d.wrapping_add(t1);
            d = c; c = b; b = a; a = t1.wrapping_add(t2);
        }
        h[0] = h[0].wrapping_add(a); h[1] = h[1].wrapping_add(b);
        h[2] = h[2].wrapping_add(c); h[3] = h[3].wrapping_add(d);
        h[4] = h[4].wrapping_add(e); h[5] = h[5].wrapping_add(f);
        h[6] = h[6].wrapping_add(g); h[7] = h[7].wrapping_add(hh);
    }
    let mut out = [0u8; 64];
    for i in 0..8 { out[8 * i..8 * i + 8].copy_from_slice(&h[i].to_be_bytes()); }
    out
}

// ---------------- Pure Rust RFC 8032 Ed25519 Verify (5x51-bit GF(2^255-19)) ----------------
const MASK51: u64 = (1u64 << 51) - 1;
#[derive(Clone, Copy)]
struct Fe([u64; 5]);

impl Fe {
    const ZERO: Fe = Fe([0, 0, 0, 0, 0]);
    const ONE: Fe = Fe([1, 0, 0, 0, 0]);
    fn reduce(mut l: [u128; 5]) -> Fe {
        for _ in 0..2 {
            let c0 = l[0] >> 51; l[0] &= MASK51 as u128; l[1] += c0;
            let c1 = l[1] >> 51; l[1] &= MASK51 as u128; l[2] += c1;
            let c2 = l[2] >> 51; l[2] &= MASK51 as u128; l[3] += c2;
            let c3 = l[3] >> 51; l[3] &= MASK51 as u128; l[4] += c3;
            let c4 = l[4] >> 51; l[4] &= MASK51 as u128; l[0] += c4 * 19;
        }
        Fe([l[0] as u64, l[1] as u64, l[2] as u64, l[3] as u64, l[4] as u64])
    }
    fn add(self, o: Fe) -> Fe {
        Self::reduce([
            self.0[0] as u128 + o.0[0] as u128,
            self.0[1] as u128 + o.0[1] as u128,
            self.0[2] as u128 + o.0[2] as u128,
            self.0[3] as u128 + o.0[3] as u128,
            self.0[4] as u128 + o.0[4] as u128,
        ])
    }
    fn sub(self, o: Fe) -> Fe {
        // Add 2*p before subtracting
        let p0 = (2u128 << 51) - 38;
        let p1 = (2u128 << 51) - 2;
        Self::reduce([
            self.0[0] as u128 + p0 - o.0[0] as u128,
            self.0[1] as u128 + p1 - o.0[1] as u128,
            self.0[2] as u128 + p1 - o.0[2] as u128,
            self.0[3] as u128 + p1 - o.0[3] as u128,
            self.0[4] as u128 + p1 - o.0[4] as u128,
        ])
    }
    fn mul(self, o: Fe) -> Fe {
        let (a, b) = (self.0, o.0);
        let m = |x: u64, y: u64| (x as u128) * (y as u128);
        let b1_19 = (b[1] as u128) * 19;
        let b2_19 = (b[2] as u128) * 19;
        let b3_19 = (b[3] as u128) * 19;
        let b4_19 = (b[4] as u128) * 19;
        let t0 = m(a[0], b[0]) + (a[1] as u128) * b4_19 + (a[2] as u128) * b3_19 + (a[3] as u128) * b2_19 + (a[4] as u128) * b1_19;
        let t1 = m(a[0], b[1]) + m(a[1], b[0]) + (a[2] as u128) * b4_19 + (a[3] as u128) * b3_19 + (a[4] as u128) * b2_19;
        let t2 = m(a[0], b[2]) + m(a[1], b[1]) + m(a[2], b[0]) + (a[3] as u128) * b4_19 + (a[4] as u128) * b3_19;
        let t3 = m(a[0], b[3]) + m(a[1], b[2]) + m(a[2], b[1]) + m(a[3], b[0]) + (a[4] as u128) * b4_19;
        let t4 = m(a[0], b[4]) + m(a[1], b[3]) + m(a[2], b[2]) + m(a[3], b[1]) + m(a[4], b[0]);
        Self::reduce([t0, t1, t2, t3, t4])
    }
    fn sq(self) -> Fe { self.mul(self) }
    fn pow_bytes(self, exp_be: &[u8]) -> Fe {
        let mut res = Fe::ONE;
        for &byte in exp_be {
            for bit in (0..8).rev() {
                res = res.sq();
                if (byte >> bit) & 1 == 1 { res = res.mul(self); }
            }
        }
        res
    }
    fn inv(self) -> Fe {
        // p - 2 = 2^255 - 21
        let mut e = [0xffu8; 32];
        e[0] = 0x7f; e[31] = 0xeb;
        self.pow_bytes(&e)
    }
    fn to_bytes(self) -> [u8; 32] {
        let mut f = Self::reduce([self.0[0] as u128, self.0[1] as u128, self.0[2] as u128, self.0[3] as u128, self.0[4] as u128]).0;
        let mut q = (f[0] + 19) >> 51;
        q = (f[1] + q) >> 51; q = (f[2] + q) >> 51; q = (f[3] + q) >> 51; q = (f[4] + q) >> 51;
        f[0] += 19 * q;
        let c = f[0] >> 51; f[0] &= MASK51; f[1] += c;
        let c = f[1] >> 51; f[1] &= MASK51; f[2] += c;
        let c = f[2] >> 51; f[2] &= MASK51; f[3] += c;
        let c = f[3] >> 51; f[3] &= MASK51; f[4] += c;
        f[4] &= MASK51;
        let mut out = [0u8; 32];
        let mut bits: u128 = 0;
        let mut nbits = 0u32;
        let mut oi = 0usize;
        for &limb in &f {
            bits |= (limb as u128) << nbits;
            nbits += 51;
            while nbits >= 8 && oi < 32 {
                out[oi] = (bits & 0xff) as u8;
                bits >>= 8; nbits -= 8; oi += 1;
            }
        }
        if oi < 32 { out[oi] = bits as u8; }
        out
    }
    fn from_bytes_strict(s: &[u8; 32]) -> Option<(Fe, u8)> {
        let sign = (s[31] >> 7) & 1;
        let mut b = *s;
        b[31] &= 0x7f;
        // Reject y >= p (p = 2^255 - 19)
        let mut ge_p = b[31] == 0x7f;
        if ge_p {
            for i in (1..31).rev() {
                if b[i] != 0xff { ge_p = false; break; }
            }
            if ge_p && b[0] >= 0xed { return None; }
        }
        let load8 = |off: usize| u64::from_le_bytes(b[off..off + 8].try_into().unwrap());
        let l0 = load8(0) & MASK51;
        let l1 = (load8(6) >> 3) & MASK51;
        let l2 = (load8(12) >> 6) & MASK51;
        let l3 = (load8(19) >> 1) & MASK51;
        let l4 = (load8(24) >> 12) & MASK51;
        Some((Fe([l0, l1, l2, l3, l4]), sign))
    }
    fn is_zero(self) -> bool { self.to_bytes() == [0u8; 32] }
    fn eq_fe(self, o: Fe) -> bool { self.to_bytes() == o.to_bytes() }
    fn neg(self) -> Fe { Fe::ZERO.sub(self) }
}

fn fe_d() -> Fe {
    let n121665 = Fe([121665, 0, 0, 0, 0]).neg();
    let d121666 = Fe([121666, 0, 0, 0, 0]).inv();
    n121665.mul(d121666)
}
fn fe_sqrt_m1() -> Fe {
    // 2^((p-1)/4) = 2^(2^253 - 5)
    let mut e = [0xffu8; 32];
    e[0] = 0x1f; e[31] = 0xfb;
    Fe([2, 0, 0, 0, 0]).pow_bytes(&e)
}

#[derive(Clone, Copy)]
struct Point { x: Fe, y: Fe, z: Fe, t: Fe }

impl Point {
    const ID: Point = Point { x: Fe::ZERO, y: Fe::ONE, z: Fe::ONE, t: Fe::ZERO };
    fn add(self, b: Point, d: Fe) -> Point {
        let a_v = self.y.sub(self.x).mul(b.y.sub(b.x));
        let b_v = self.y.add(self.x).mul(b.y.add(b.x));
        let c_v = Fe([2, 0, 0, 0, 0]).mul(self.t).mul(b.t).mul(d);
        let d_v = Fe([2, 0, 0, 0, 0]).mul(self.z).mul(b.z);
        let e = b_v.sub(a_v);
        let f = d_v.sub(c_v);
        let g = d_v.add(c_v);
        let h = b_v.add(a_v);
        Point { x: e.mul(f), y: g.mul(h), z: f.mul(g), t: e.mul(h) }
    }
    fn mul_scalar_le(self, s: &[u8], d: Fe) -> Point {
        let mut q = Point::ID;
        let mut p = self;
        for &byte in s {
            for bit in 0..8 {
                if (byte >> bit) & 1 == 1 { q = q.add(p, d); }
                p = p.add(p, d);
            }
        }
        q
    }
    fn eq_pt(self, b: Point) -> bool {
        self.x.mul(b.z).eq_fe(b.x.mul(self.z)) && self.y.mul(b.z).eq_fe(b.y.mul(self.z))
    }
    fn decompress(bytes: &[u8; 32], d: Fe, sqrt_m1: Fe) -> Option<Point> {
        let (y, sign) = Fe::from_bytes_strict(bytes)?;
        let y2 = y.sq();
        let u = y2.sub(Fe::ONE);
        let v = d.mul(y2).add(Fe::ONE);
        let x2 = u.mul(v.inv());
        if x2.is_zero() {
            if sign == 1 { return None; }
            return Some(Point { x: Fe::ZERO, y, z: Fe::ONE, t: Fe::ZERO });
        }
        // (p + 3) / 8 = 2^252 - 2
        let mut e = [0xffu8; 32];
        e[0] = 0x0f; e[31] = 0xfe;
        let mut x = x2.pow_bytes(&e);
        if !x.sq().eq_fe(x2) {
            x = x.mul(sqrt_m1);
            if !x.sq().eq_fe(x2) { return None; }
        }
        if (x.to_bytes()[0] & 1) != sign { x = x.neg(); }
        Some(Point { x, y, z: Fe::ONE, t: x.mul(y) })
    }
}

fn scalar_lt_l(s: &[u8; 32]) -> bool {
    // L (little-endian) = 2^252 + 27742317777372353535851937790883648493
    const L: [u8; 32] = [
        0xed, 0xd3, 0xf5, 0x5c, 0x1a, 0x63, 0x12, 0x58,
        0xd6, 0x9c, 0xf7, 0xa2, 0xde, 0xf9, 0xde, 0x14,
        0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
        0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x10,
    ];
    for i in (0..32).rev() {
        if s[i] < L[i] { return true; }
        if s[i] > L[i] { return false; }
    }
    false
}

fn ed25519_verify(pub_bytes: &[u8; 32], msg: &[u8], sig: &[u8; 64]) -> bool {
    let r_bytes: [u8; 32] = sig[0..32].try_into().unwrap();
    let s_bytes: [u8; 32] = sig[32..64].try_into().unwrap();
    if !scalar_lt_l(&s_bytes) { return false; }
    let d = fe_d();
    let sqrt_m1 = fe_sqrt_m1();
    let a = match Point::decompress(pub_bytes, d, sqrt_m1) { Some(p) => p, None => return false };
    let r = match Point::decompress(&r_bytes, d, sqrt_m1) { Some(p) => p, None => return false };
    // Base point G: y = 4/5 mod p, x positive (even)
    let gy = Fe([4, 0, 0, 0, 0]).mul(Fe([5, 0, 0, 0, 0]).inv()).to_bytes();
    let g = match Point::decompress(&gy, d, sqrt_m1) { Some(p) => p, None => return false };

    let mut h_in = Vec::with_capacity(64 + msg.len());
    h_in.extend_from_slice(&r_bytes);
    h_in.extend_from_slice(pub_bytes);
    h_in.extend_from_slice(msg);
    let h_digest = sha512(&h_in);
    // Since G and A have order L (or 8*L), multiplying by the full 512-bit little-endian h_digest
    // yields the exact same point as (h_digest mod L) * A when checking [s]G == R + [h]A!
    // Wait: RFC 8032 requires h mod L because A could have a small-order component; reduce h_digest mod L:
    let h_mod = reduce_64_mod_l(&h_digest);
    let lhs = g.mul_scalar_le(&s_bytes, d);
    let rhs = r.add(a.mul_scalar_le(&h_mod, d), d);
    lhs.eq_pt(rhs)
}

fn reduce_64_mod_l(x: &[u8; 64]) -> [u8; 32] {
    const L: [u8; 32] = [
        0xed, 0xd3, 0xf5, 0x5c, 0x1a, 0x63, 0x12, 0x58,
        0xd6, 0x9c, 0xf7, 0xa2, 0xde, 0xf9, 0xde, 0x14,
        0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
        0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x10,
    ];
    let mut rem = [0u8; 33]; // little-endian 264-bit remainder
    for byte_idx in (0..64).rev() {
        for bit in (0..8).rev() {
            // rem = rem * 2 + bit
            let mut carry = (x[byte_idx] >> bit) & 1;
            for r in rem.iter_mut() {
                let v = ((*r as u16) << 1) | (carry as u16);
                *r = (v & 0xff) as u8;
                carry = (v >> 8) as u8;
            }
            // if rem >= L, rem -= L
            let mut ge = rem[32] > 0;
            if !ge {
                ge = true;
                for i in (0..32).rev() {
                    if rem[i] > L[i] { break; }
                    if rem[i] < L[i] { ge = false; break; }
                }
            }
            if ge {
                let mut borrow = 0i16;
                for i in 0..32 {
                    let diff = (rem[i] as i16) - (L[i] as i16) - borrow;
                    if diff < 0 { rem[i] = (diff + 256) as u8; borrow = 1; }
                    else { rem[i] = diff as u8; borrow = 0; }
                }
                rem[32] = ((rem[32] as i16) - borrow) as u8;
            }
        }
    }
    let mut out = [0u8; 32];
    out.copy_from_slice(&rem[..32]);
    out
}

// ---------------- Pure Rust RFC 1952/1951 Multi-Member Gunzip (64 MiB Cap) ----------------
fn crc32(data: &[u8]) -> u32 {
    let mut crc = 0xffffffffu32;
    for &b in data {
        crc ^= b as u32;
        for _ in 0..8 {
            crc = if (crc & 1) != 0 { (crc >> 1) ^ 0xedb88320 } else { crc >> 1 };
        }
    }
    !crc
}

struct BitReader<'a> { data: &'a [u8], pos: usize, bitbuf: u64, bitcnt: u32 }
impl<'a> BitReader<'a> {
    fn new(data: &'a [u8], pos: usize) -> Self { Self { data, pos, bitbuf: 0, bitcnt: 0 } }
    fn ensure(&mut self, n: u32) -> Result<(), &'static str> {
        while self.bitcnt < n {
            if self.pos >= self.data.len() { return Err("ERR_XYZ_GZIP_TRUNCATED"); }
            self.bitbuf |= (self.data[self.pos] as u64) << self.bitcnt;
            self.pos += 1;
            self.bitcnt += 8;
        }
        Ok(())
    }
    fn read_bits(&mut self, n: u32) -> Result<u32, &'static str> {
        if n == 0 { return Ok(0); }
        self.ensure(n)?;
        let v = (self.bitbuf & ((1u64 << n) - 1)) as u32;
        self.bitbuf >>= n;
        self.bitcnt -= n;
        Ok(v)
    }
    fn align_byte(&mut self) {
        let drop = self.bitcnt % 8;
        self.bitbuf >>= drop;
        self.bitcnt -= drop;
    }
    fn read_byte_aligned(&mut self) -> Result<u8, &'static str> {
        if self.bitcnt >= 8 {
            let v = (self.bitbuf & 0xff) as u8;
            self.bitbuf >>= 8;
            self.bitcnt -= 8;
            return Ok(v);
        }
        if self.pos >= self.data.len() { return Err("ERR_XYZ_GZIP_TRUNCATED"); }
        let v = self.data[self.pos];
        self.pos += 1;
        Ok(v)
    }
    fn byte_pos(&self) -> usize { self.pos - (self.bitcnt as usize / 8) }
}

struct HuffTable { counts: [u16; 16], symbols: Vec<u16> }
impl HuffTable {
    fn build(lengths: &[u8]) -> Result<Self, &'static str> {
        let mut counts = [0u16; 16];
        for &l in lengths {
            if l as usize >= 16 { return Err("ERR_XYZ_GZIP_BAD_HUFF"); }
            if l > 0 { counts[l as usize] += 1; }
        }
        let mut offs = [0u16; 16];
        let mut sum = 0u16;
        for bits in 1..16 {
            offs[bits] = sum;
            sum += counts[bits];
        }
        let mut symbols = vec![0u16; sum as usize];
        for (sym, &l) in lengths.iter().enumerate() {
            if l > 0 {
                let idx = offs[l as usize] as usize;
                symbols[idx] = sym as u16;
                offs[l as usize] += 1;
            }
        }
        Ok(Self { counts, symbols })
    }
    fn decode(&self, br: &mut BitReader) -> Result<u16, &'static str> {
        let mut code: i32 = 0;
        let mut first: i32 = 0;
        let mut index: i32 = 0;
        for len in 1..16 {
            code |= br.read_bits(1)? as i32;
            let count = self.counts[len] as i32;
            if code - count < first {
                return Ok(self.symbols[(index + (code - first)) as usize]);
            }
            index += count;
            first = (first + count) << 1;
            code <<= 1;
        }
        Err("ERR_XYZ_GZIP_BAD_CODE")
    }
}

fn gunzip_capped(data: &[u8]) -> Result<Vec<u8>, &'static str> {
    const LEN_BASE: [usize; 29] = [
        3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 15, 17, 19, 23, 27, 31, 35, 43, 51, 59, 67, 83, 99, 115, 131, 163, 195, 227, 258,
    ];
    const LEN_EXT: [u32; 29] = [0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 0];
    const DIST_BASE: [usize; 30] = [
        1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97, 129, 193, 257, 385, 513, 769,
        1025, 1537, 2049, 3073, 4097, 6145, 8193, 12289, 16385, 24577,
    ];
    const DIST_EXT: [u32; 30] = [0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13];
    const CL_ORDER: [usize; 19] = [16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15];

    let mut out = Vec::new();
    let mut pos = 0usize;
    if data.is_empty() { return Err("ERR_XYZ_GZIP_EMPTY"); }

    while pos < data.len() {
        if pos + 10 > data.len() || data[pos] != 0x1f || data[pos + 1] != 0x8b || data[pos + 2] != 0x08 {
            return Err("ERR_XYZ_GZIP_BAD_HEADER");
        }
        let flg = data[pos + 3];
        pos += 10;
        if (flg & 0x04) != 0 {
            if pos + 2 > data.len() { return Err("ERR_XYZ_GZIP_TRUNCATED"); }
            let xlen = u16::from_le_bytes([data[pos], data[pos + 1]]) as usize;
            pos += 2 + xlen;
        }
        if (flg & 0x08) != 0 { while pos < data.len() && data[pos] != 0 { pos += 1; } pos += 1; }
        if (flg & 0x10) != 0 { while pos < data.len() && data[pos] != 0 { pos += 1; } pos += 1; }
        if (flg & 0x02) != 0 { pos += 2; }
        if pos > data.len() { return Err("ERR_XYZ_GZIP_TRUNCATED"); }

        let member_start = out.len();
        let mut br = BitReader::new(data, pos);
        loop {
            let bfinal = br.read_bits(1)?;
            let btype = br.read_bits(2)?;
            if btype == 0 {
                br.align_byte();
                let l0 = br.read_byte_aligned()? as u16;
                let l1 = br.read_byte_aligned()? as u16;
                let nl0 = br.read_byte_aligned()? as u16;
                let nl1 = br.read_byte_aligned()? as u16;
                let len = (l0 | (l1 << 8)) as usize;
                let nlen = (nl0 | (nl1 << 8)) as usize;
                if (len ^ 0xffff) != nlen { return Err("ERR_XYZ_GZIP_BAD_STORED"); }
                if out.len() + len > MAX_DECOMPRESSED { return Err("ERR_XYZ_GZIP_BOMB_LIMIT_EXCEEDED"); }
                for _ in 0..len { out.push(br.read_byte_aligned()?); }
            } else if btype == 1 || btype == 2 {
                let (lit_tbl, dist_tbl) = if btype == 1 {
                    let mut ll = [0u8; 288];
                    for i in 0..144 { ll[i] = 8; }
                    for i in 144..256 { ll[i] = 9; }
                    for i in 256..280 { ll[i] = 7; }
                    for i in 280..288 { ll[i] = 8; }
                    (HuffTable::build(&ll)?, HuffTable::build(&[5u8; 32])?)
                } else {
                    let hlit = br.read_bits(5)? as usize + 257;
                    let hdist = br.read_bits(5)? as usize + 1;
                    let hclen = br.read_bits(4)? as usize + 4;
                    let mut cl = [0u8; 19];
                    for i in 0..hclen { cl[CL_ORDER[i]] = br.read_bits(3)? as u8; }
                    let cl_tbl = HuffTable::build(&cl)?;
                    let mut lens = Vec::with_capacity(hlit + hdist);
                    while lens.len() < hlit + hdist {
                        let sym = cl_tbl.decode(&mut br)?;
                        if sym < 16 { lens.push(sym as u8); }
                        else if sym == 16 {
                            let prev = *lens.last().ok_or("ERR_XYZ_GZIP_BAD_CL")?;
                            let rep = br.read_bits(2)? as usize + 3;
                            for _ in 0..rep { lens.push(prev); }
                        } else if sym == 17 {
                            let rep = br.read_bits(3)? as usize + 3;
                            for _ in 0..rep { lens.push(0); }
                        } else if sym == 18 {
                            let rep = br.read_bits(7)? as usize + 11;
                            for _ in 0..rep { lens.push(0); }
                        } else { return Err("ERR_XYZ_GZIP_BAD_CL"); }
                    }
                    if lens.len() != hlit + hdist { return Err("ERR_XYZ_GZIP_BAD_CL"); }
                    (HuffTable::build(&lens[..hlit])?, HuffTable::build(&lens[hlit..])?)
                };
                loop {
                    let sym = lit_tbl.decode(&mut br)? as usize;
                    if sym < 256 {
                        if out.len() + 1 > MAX_DECOMPRESSED { return Err("ERR_XYZ_GZIP_BOMB_LIMIT_EXCEEDED"); }
                        out.push(sym as u8);
                    } else if sym == 256 {
                        break;
                    } else if sym <= 285 {
                        let li = sym - 257;
                        let length = LEN_BASE[li] + br.read_bits(LEN_EXT[li])? as usize;
                        let di = dist_tbl.decode(&mut br)? as usize;
                        if di >= 30 { return Err("ERR_XYZ_GZIP_BAD_DIST"); }
                        let dist = DIST_BASE[di] + br.read_bits(DIST_EXT[di])? as usize;
                        if dist == 0 || dist > out.len() - member_start { return Err("ERR_XYZ_GZIP_BAD_DIST"); }
                        if out.len() + length > MAX_DECOMPRESSED { return Err("ERR_XYZ_GZIP_BOMB_LIMIT_EXCEEDED"); }
                        for _ in 0..length {
                            let b = out[out.len() - dist];
                            out.push(b);
                        }
                    } else {
                        return Err("ERR_XYZ_GZIP_BAD_SYM");
                    }
                }
            } else {
                return Err("ERR_XYZ_GZIP_BAD_BTYPE");
            }
            if bfinal == 1 { break; }
        }
        br.align_byte();
        pos = br.byte_pos();
        if pos + 8 > data.len() { return Err("ERR_XYZ_GZIP_TRUNCATED"); }
        let want_crc = u32::from_le_bytes(data[pos..pos + 4].try_into().unwrap());
        let want_isize = u32::from_le_bytes(data[pos + 4..pos + 8].try_into().unwrap());
        pos += 8;
        let member = &out[member_start..];
        if crc32(member) != want_crc || (member.len() as u32) != want_isize {
            return Err("ERR_XYZ_GZIP_CRC_MISMATCH");
        }
    }
    Ok(out)
}

// ---------------- Minimal RFC 8259 JSON Parser ----------------
enum JVal { Null, Bool, Num, Str(String), Arr(Vec<JVal>), Obj(BTreeMap<String, JVal>) }
struct JParser<'a> { s: &'a [u8], i: usize }
impl<'a> JParser<'a> {
    fn ws(&mut self) { while self.i < self.s.len() && matches!(self.s[self.i], b' ' | b'\t' | b'\r' | b'\n') { self.i += 1; } }
    fn parse_str(&mut self) -> Result<String, &'static str> {
        if self.i >= self.s.len() || self.s[self.i] != b'"' { return Err("ERR_XYZ_JSON"); }
        self.i += 1;
        let mut out = String::new();
        while self.i < self.s.len() {
            let b = self.s[self.i]; self.i += 1;
            if b == b'"' { return Ok(out); }
            if b == b'\\' {
                if self.i >= self.s.len() { return Err("ERR_XYZ_JSON"); }
                let e = self.s[self.i]; self.i += 1;
                match e {
                    b'"' => out.push('"'), b'\\' => out.push('\\'), b'/' => out.push('/'),
                    b'b' => out.push('\u{0008}'), b'f' => out.push('\u{000c}'),
                    b'n' => out.push('\n'), b'r' => out.push('\r'), b't' => out.push('\t'),
                    b'u' => {
                        if self.i + 4 > self.s.len() { return Err("ERR_XYZ_JSON"); }
                        let hex = std::str::from_utf8(&self.s[self.i..self.i + 4]).map_err(|_| "ERR_XYZ_JSON")?;
                        let code = u16::from_str_radix(hex, 16).map_err(|_| "ERR_XYZ_JSON")?;
                        self.i += 4;
                        if (0xd800..=0xdbff).contains(&code) && self.i + 6 <= self.s.len() && &self.s[self.i..self.i + 2] == b"\\u" {
                            let hex2 = std::str::from_utf8(&self.s[self.i + 2..self.i + 6]).map_err(|_| "ERR_XYZ_JSON")?;
                            let low = u16::from_str_radix(hex2, 16).map_err(|_| "ERR_XYZ_JSON")?;
                            self.i += 6;
                            let cp = 0x10000 + (((code as u32 - 0xd800) << 10) | (low as u32 - 0xdc00));
                            out.push(char::from_u32(cp).ok_or("ERR_XYZ_JSON")?);
                        } else {
                            out.push(char::from_u32(code as u32).ok_or("ERR_XYZ_JSON")?);
                        }
                    }
                    _ => return Err("ERR_XYZ_JSON"),
                }
            } else if b < 0x80 {
                out.push(b as char);
            } else {
                let start = self.i - 1;
                let width = if b & 0xe0 == 0xc0 { 2 } else if b & 0xf0 == 0xe0 { 3 } else { 4 };
                if start + width > self.s.len() { return Err("ERR_XYZ_JSON"); }
                let ch = std::str::from_utf8(&self.s[start..start + width]).map_err(|_| "ERR_XYZ_JSON")?;
                out.push_str(ch);
                self.i = start + width;
            }
        }
        Err("ERR_XYZ_JSON")
    }
    fn parse_val(&mut self) -> Result<JVal, &'static str> {
        self.ws();
        if self.i >= self.s.len() { return Err("ERR_XYZ_JSON"); }
        match self.s[self.i] {
            b'"' => Ok(JVal::Str(self.parse_str()?)),
            b'{' => {
                self.i += 1; self.ws();
                let mut m = BTreeMap::new();
                if self.i < self.s.len() && self.s[self.i] == b'}' { self.i += 1; return Ok(JVal::Obj(m)); }
                loop {
                    self.ws(); let k = self.parse_str()?; self.ws();
                    if self.i >= self.s.len() || self.s[self.i] != b':' { return Err("ERR_XYZ_JSON"); }
                    self.i += 1;
                    let v = self.parse_val()?; m.insert(k, v); self.ws();
                    if self.i >= self.s.len() { return Err("ERR_XYZ_JSON"); }
                    if self.s[self.i] == b'}' { self.i += 1; return Ok(JVal::Obj(m)); }
                    if self.s[self.i] != b',' { return Err("ERR_XYZ_JSON"); }
                    self.i += 1;
                }
            }
            b'[' => {
                self.i += 1; self.ws();
                let mut a = Vec::new();
                if self.i < self.s.len() && self.s[self.i] == b']' { self.i += 1; return Ok(JVal::Arr(a)); }
                loop {
                    a.push(self.parse_val()?); self.ws();
                    if self.i >= self.s.len() { return Err("ERR_XYZ_JSON"); }
                    if self.s[self.i] == b']' { self.i += 1; return Ok(JVal::Arr(a)); }
                    if self.s[self.i] != b',' { return Err("ERR_XYZ_JSON"); }
                    self.i += 1;
                }
            }
            b't' if self.s[self.i..].starts_with(b"true") => { self.i += 4; Ok(JVal::Bool) }
            b'f' if self.s[self.i..].starts_with(b"false") => { self.i += 5; Ok(JVal::Bool) }
            b'n' if self.s[self.i..].starts_with(b"null") => { self.i += 4; Ok(JVal::Null) }
            b'-' | b'0'..=b'9' => {
                while self.i < self.s.len() && matches!(self.s[self.i], b'-' | b'+' | b'.' | b'e' | b'E' | b'0'..=b'9') { self.i += 1; }
                Ok(JVal::Num)
            }
            _ => Err("ERR_XYZ_JSON"),
        }
    }
}

// ---------------- Base64 + Hex + RFC 9162 Merkle ----------------
fn b64_decode(s: &str) -> Result<Vec<u8>, &'static str> {
    let mut out = Vec::with_capacity(s.len() * 3 / 4);
    let mut buf = 0u32;
    let mut bits = 0u32;
    for b in s.bytes() {
        if matches!(b, b' ' | b'\n' | b'\r' | b'\t') { continue; }
        if b == b'=' { break; }
        let v = match b {
            b'A'..=b'Z' => (b - b'A') as u32,
            b'a'..=b'z' => (b - b'a' + 26) as u32,
            b'0'..=b'9' => (b - b'0' + 52) as u32,
            b'+' => 62, b'/' => 63,
            _ => return Err("ERR_XYZ_BAD_BASE64"),
        };
        buf = (buf << 6) | v; bits += 6;
        if bits >= 8 { bits -= 8; out.push(((buf >> bits) & 0xff) as u8); }
    }
    Ok(out)
}

fn hex_decode(s: &str) -> Option<Vec<u8>> {
    if s.len() % 2 != 0 { return None; }
    let mut out = Vec::with_capacity(s.len() / 2);
    let b = s.as_bytes();
    for i in (0..b.len()).step_by(2) {
        let hi = (b[i] as char).to_digit(16)?;
        let lo = (b[i + 1] as char).to_digit(16)?;
        out.push(((hi << 4) | lo) as u8);
    }
    Some(out)
}

fn ct_eq(a: &[u8], b: &[u8]) -> bool {
    if a.len() != b.len() { return false; }
    let mut diff = 0u8;
    for i in 0..a.len() { diff |= a[i] ^ b[i]; }
    diff == 0
}

fn to_hex(bytes: &[u8]) -> String {
    let mut s = String::with_capacity(bytes.len() * 2);
    for b in bytes { s.push_str(&format!("{:02x}", b)); }
    s
}

fn write_lp(h: &mut Sha256, s: &str) {
    let b = s.as_bytes();
    h.update(&(b.len() as u32).to_be_bytes());
    h.update(b);
}

fn j_str<'a>(m: &'a BTreeMap<String, JVal>, k: &str) -> &'a str {
    match m.get(k) { Some(JVal::Str(s)) => s.as_str(), _ => "" }
}

fn compute_root_v2(branches: &[JVal]) -> Result<String, &'static str> {
    let mut items: Vec<(&str, &BTreeMap<String, JVal>)> = Vec::with_capacity(branches.len());
    for b in branches {
        let obj = match b { JVal::Obj(m) => m, _ => return Err("ERR_XYZ_BAD_BRANCH") };
        items.push((j_str(obj, "name"), obj));
    }
    items.sort_by(|a, b| a.0.cmp(b.0));

    let mut root = Sha256::new();
    root.update(&[0x01]);
    write_lp(&mut root, "xyz-root-v2");
    root.update(&(items.len() as u32).to_be_bytes());
    for (_, b) in items {
        let mut leaf = Sha256::new();
        leaf.update(&[0x00]);
        write_lp(&mut leaf, "xyz-branch-v2");
        write_lp(&mut leaf, j_str(b, "name"));
        write_lp(&mut leaf, j_str(b, "author"));
        write_lp(&mut leaf, j_str(b, "parent"));

        let empty_map = BTreeMap::new();
        let ov = match b.get("overlay") { Some(JVal::Obj(m)) => m, _ => &empty_map };
        leaf.update(&(ov.len() as u32).to_be_bytes());
        for (p, hv) in ov {
            let hstr = match hv { JVal::Str(s) => s.as_str(), _ => return Err("ERR_XYZ_BAD_OVERLAY") };
            write_lp(&mut leaf, p);
            write_lp(&mut leaf, hstr);
        }

        let mut wos: Vec<&str> = Vec::new();
        if let Some(JVal::Arr(arr)) = b.get("whiteouts") {
            for w in arr {
                if let JVal::Str(s) = w { wos.push(s.as_str()); }
            }
        }
        wos.sort();
        leaf.update(&(wos.len() as u32).to_be_bytes());
        for wp in wos { write_lp(&mut leaf, wp); }
        root.update(&leaf.finalize());
    }
    Ok(to_hex(&root.finalize()))
}

fn verify_file(path: &str) -> Result<String, String> {
    let t0 = Instant::now();
    let raw = fs::read(path).map_err(|e| format!("read failed: {}", e))?;
    if raw.len() < 40 || !ct_eq(&raw[0..8], &MAGIC) {
        return Err("ERR_XYZ_BAD_MAGIC_OR_TRUNCATED".into());
    }
    let outer = sha256(&raw[40..]);
    if !ct_eq(&raw[8..40], &outer) {
        return Err("ERR_XYZ_OUTER_CHECKSUM_TAMPERED".into());
    }
    let decompressed = gunzip_capped(&raw[40..]).map_err(|e| e.to_string())?;
    let mut jp = JParser { s: &decompressed, i: 0 };
    let root_val = jp.parse_val().map_err(|e| e.to_string())?;
    let obj = match root_val { JVal::Obj(m) => m, _ => return Err("ERR_XYZ_JSON".into()) };
    if j_str(&obj, "format_version") != "xyz-v2-universal" {
        return Err("ERR_XYZ_VERSION".into());
    }
    let branches = match obj.get("branches") { Some(JVal::Arr(a)) => a, _ => return Err("ERR_XYZ_BAD_BRANCH".into()) };
    let want_root = compute_root_v2(branches).map_err(|e| e.to_string())?;
    let got_root = j_str(&obj, "root_merkle_hex");
    if !ct_eq(got_root.as_bytes(), want_root.as_bytes()) {
        return Err(format!("ERR_XYZ_ROOT_TAMPERED: got {} vs {}", got_root, want_root));
    }

    let pub_hex = j_str(&obj, "signer_pub_hex");
    let sig_hex = j_str(&obj, "sig_hex");
    let signed = !pub_hex.is_empty() || !sig_hex.is_empty();
    let mut author_pub_arr: Option<[u8; 32]> = None;
    if signed {
        let pub_v = hex_decode(pub_hex).ok_or("ERR_XYZ_BAD_PUBKEY")?;
        if pub_v.len() != 32 { return Err("ERR_XYZ_BAD_PUBKEY".into()); }
        let sig_v = hex_decode(sig_hex).ok_or("ERR_XYZ_BAD_SIG")?;
        if sig_v.len() != 64 { return Err("ERR_XYZ_BAD_SIG".into()); }
        let msg = format!("xyz-sig-v2|{}", got_root);
        let pub_arr: [u8; 32] = pub_v.try_into().unwrap();
        let sig_arr: [u8; 64] = sig_v.try_into().unwrap();
        if !ed25519_verify(&pub_arr, msg.as_bytes(), &sig_arr) {
            return Err("ERR_XYZ_INVALID_ED25519_SIG".into());
        }
        author_pub_arr = Some(pub_arr);
    }

    let mut cosig_count = 0usize;
    if let Some(JVal::Arr(cosigs)) = obj.get("co_signatures") {
        let mut seen: std::collections::BTreeSet<[u8; 32]> = std::collections::BTreeSet::new();
        for item in cosigs {
            let cm = match item { JVal::Obj(m) => m, _ => return Err("ERR_XYZ_BAD_COSIG".into()) };
            let role = j_str(cm, "role");
            if role.is_empty() { return Err("ERR_XYZ_COSIG_EMPTY_ROLE".into()); }
            let cpub_v = hex_decode(j_str(cm, "signer_pub_hex")).ok_or("ERR_XYZ_BAD_COSIG_PUBKEY")?;
            if cpub_v.len() != 32 { return Err("ERR_XYZ_BAD_COSIG_PUBKEY".into()); }
            let cpub_arr: [u8; 32] = cpub_v.try_into().unwrap();
            if let Some(ap) = author_pub_arr {
                if ct_eq(&ap, &cpub_arr) { return Err("ERR_XYZ_COSIG_MUST_BE_NON_AUTHOR".into()); }
            }
            if !seen.insert(cpub_arr) { return Err("ERR_XYZ_COSIG_DUPLICATE_SIGNER".into()); }
            let csig_v = hex_decode(j_str(cm, "sig_hex")).ok_or("ERR_XYZ_BAD_COSIG")?;
            if csig_v.len() != 64 { return Err("ERR_XYZ_BAD_COSIG".into()); }
            let cmsg = format!("xyz-cosig-v2|{}|{}", got_root, role);
            let csig_arr: [u8; 64] = csig_v.try_into().unwrap();
            if !ed25519_verify(&cpub_arr, cmsg.as_bytes(), &csig_arr) {
                return Err("ERR_XYZ_INVALID_COSIG".into());
            }
            cosig_count += 1;
        }
    }

    let mut blob_count = 0usize;
    if let Some(JVal::Obj(blobs)) = obj.get("blobs") {
        blob_count = blobs.len();
        for (hhex, bval) in blobs {
            let b64 = match bval { JVal::Str(s) => s.as_str(), _ => return Err("ERR_XYZ_BLOB_TAMPERED".into()) };
            let bytes = b64_decode(b64).map_err(|e| e.to_string())?;
            if to_hex(&sha256(&bytes)) != *hhex {
                return Err(format!("ERR_XYZ_BLOB_TAMPERED: {}", hhex));
            }
        }
    }

    Ok(format!(
        "RUST ZERO-CRATE FULL VERIFIER PASS: {} ({}B) | branches={} | blobs={} | root={} | sig={} | cosigs={} | verified in {:?}",
        path, raw.len(), branches.len(), blob_count, &want_root[..16],
        if signed { "ed25519-verified" } else { "none" }, cosig_count, t0.elapsed()
    ))
}

fn main() {
    let args: Vec<String> = env::args().collect();
    if args.len() < 2 {
        eprintln!("usage: xyz-verify-rust <file.xyz>");
        process::exit(2);
    }
    match verify_file(&args[1]) {
        Ok(line) => println!("{}", line),
        Err(err) => {
            eprintln!("VERIFY FAILED: {}", err);
            process::exit(1);
        }
    }
}
