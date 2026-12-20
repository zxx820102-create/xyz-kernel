// 心钥对象库 v2 向量的第二种实现：只用 Node 内置的 WebCrypto（crypto.subtle）重算 docs/vault/vectors.json。
// 规格见 docs/vault/HOW-TO-OPEN.md。用法：在仓库根目录 node verifiers/web/vault-vectors.cjs；vectors.cjs 也会调用它。
'use strict';
const fs = require('node:fs'), path = require('node:path'), assert = require('node:assert/strict');
const subtle = require('node:crypto').webcrypto.subtle;
const hex = (s) => Uint8Array.from(s.match(/../g) || [], (b) => parseInt(b, 16));
const toHex = (u) => Array.from(u, (b) => b.toString(16).padStart(2, '0')).join('');
const utf8 = (s) => new TextEncoder().encode(s);
const cat = (...a) => { const o = new Uint8Array(a.reduce((n, x) => n + x.length, 0)); let i = 0; for (const x of a) { o.set(x, i); i += x.length; } return o; };
const sha = async (u) => toHex(new Uint8Array(await subtle.digest('SHA-256', u)));
const xor = (a, b) => a.map((x, i) => x ^ b[i]);
const be = (v, n) => { const o = new Uint8Array(n); for (let i = n - 1; i >= 0; i--) { o[i] = v % 256; v = Math.floor(v / 256); } return o; };
async function hkdf(ikm, salt, info, len) {
  const k = await subtle.importKey('raw', ikm, 'HKDF', false, ['deriveBits']);
  return new Uint8Array(await subtle.deriveBits({ name: 'HKDF', hash: 'SHA-256', salt, info: typeof info === 'string' ? utf8(info) : info }, k, len * 8));
}
async function seal(key, iv, pt, aad) {
  const k = await subtle.importKey('raw', key, 'AES-GCM', false, ['encrypt']);
  return new Uint8Array(await subtle.encrypt({ name: 'AES-GCM', iv, additionalData: aad, tagLength: 128 }, k, pt));
}
const log2 = (x) => { let e = 0; while (2 ** (e + 1) <= x) e++; return e; };
function padme(l) { l = Math.max(l, 4096); const e = log2(l), step = 2 ** (e - log2(e) - 1); return Math.ceil(l / step) * step; }
const gmul = (a, b) => { let p = 0; for (let i = 0; i < 8; i++) { if (b & 1) p ^= a; const hi = a & 0x80; a = (a << 1) & 0xff; if (hi) a ^= 0x1b; b >>= 1; } return p; };

async function main() {
  const v = JSON.parse(fs.readFileSync(path.join(__dirname, '../../docs/vault/vectors.json'), 'utf8'));
  assert.equal(v.schema, 'xyz.vault.vectors.v2');
  // §3、§11 固定必测输入。只排序副本，保留重复项供比较。
  assert.deepEqual(v.padme.map((pair) => {
    assert.ok(Array.isArray(pair) && pair.length === 2, 'padme pair');
    return pair[0];
  }).sort((a, b) => a - b), [0, 1, 3, 4096, 4097, 5000, 1048575, 1048576, 1048577, 5242880, 5242881], 'padme inputs');
  assert.deepEqual(v.hkdf.map((h) => [h.info, h.length]).sort(), [
    ['xyz/fpr/v2', 8], ['xyz/keybook/v2', 32], ['xyz/manifest/v2', 32], ['xyz/receipt/v2', 32],
  ], 'hkdf purposes and lengths');
  // §3：四个子钥、指纹、钥匙本必须出自同一把 HK、同一个库 ID。
  for (const h of v.hkdf) assert.ok(h.ikm === v.keybook_shard.hk && h.ikm === v.fingerprint.hk &&
    h.salt === v.keybook_shard.vault && h.salt === v.fingerprint.vault, 'hkdf ' + h.info + ': same HK and vault-id as keybook_shard/fingerprint (§3)');
  let checks = 0;
  const eq = (got, want, what) => { assert.equal(got, want, what); checks++; };
  eq(toHex(await hkdf(hex('0b'.repeat(22)), hex('000102030405060708090a0b0c'), hex('f0f1f2f3f4f5f6f7f8f9'), 42)),
    '3cb25f25faacd57a90434f64d0362f2a2d2d0a90cf1a5a4c5db02d56ecc4c5bf34007208d5b887185865', 'RFC 5869 A.1');
  for (const [l, p] of v.padme) eq(padme(l), p, 'padme ' + l);
  for (const h of v.hkdf) eq(toHex(await hkdf(hex(h.ikm), hex(h.salt), h.info, h.length)), h.okm, 'hkdf ' + h.info);
  const f = toHex(await hkdf(hex(v.fingerprint.hk), hex(v.fingerprint.vault), 'xyz/fpr/v2', 8)).toUpperCase();
  eq(f.match(/..../g).join(' '), v.fingerprint.display, 'fingerprint');
  const streams = new Map([
    ['empty', { size: 0, chunks: 1, literal: '' }], ['XYZ', { size: 3, chunks: 1, literal: '58595a' }],
    ['1MiB', { size: 1048576, chunks: 1 }], ['1MiB+1', { size: 1048577, chunks: 2 }],
  ]);
  const seen = new Set();
  for (const s of v.stream) {
    const want = streams.get(s.name);
    assert.ok(want, 'unknown or repeated stream ' + s.name);
    streams.delete(s.name);
    // §5：一把 CEK 只封一个对象一次。四个对象的 CEK、对象 ID 两两不同。
    for (const key of ['cek ' + s.cek, 'object_id ' + s.object_id]) {
      assert.ok(!seen.has(key), s.name + ' reuses ' + key + ' (§5)');
      seen.add(key);
    }
    assert.ok(Array.isArray(s.chunks), s.name + ' chunk list');
    assert.equal(s.chunks.length, want.chunks, s.name + ' required chunks');
    assert.equal(s.plaintext_hex, want.literal, s.name + ' plaintext_hex');
    assert.equal(s.plaintext_gen_len, want.literal === undefined ? want.size : undefined, s.name + ' plaintext_gen_len');
    const content = s.plaintext_gen_len === undefined ? hex(s.plaintext_hex)
      : Uint8Array.from({ length: s.plaintext_gen_len }, (_, i) => i % 251);
    assert.equal(content.byteLength, want.size, s.name + ' plaintext bytes');
    eq(await sha(content), s.plaintext_sha256, s.name + ' sha256');
    const padded = new Uint8Array(padme(content.length));
    padded.set(content);
    eq(padded.length, s.padded_len, s.name + ' padded');
    const n = Math.ceil(padded.length / 1048576), aad = cat(utf8('XYZO'), hex('00000002'), hex(s.object_id));
    eq(n, s.chunks.length, s.name + ' chunks');
    for (let i = 0; i < n; i++) {
      const nonce = cat(be(i, 11), [i === n - 1 ? 1 : 0]);
      const c = await seal(hex(s.cek), nonce, padded.subarray(i * 1048576, (i + 1) * 1048576), aad);
      eq(toHex(nonce), s.chunks[i].nonce, s.name + ' nonce ' + i);
      eq(c.length, s.chunks[i].len, s.name + ' len ' + i);
      eq(await sha(c), s.chunks[i].sha256, s.name + ' chunk ' + i);
    }
  }
  assert.equal(streams.size, 0, 'missing stream: ' + [...streams.keys()].join(', '));
  const k = v.keybook_shard, magic = cat(utf8('XYZK'), hex('00000002')), j = utf8(k.json);
  const pt = new Uint8Array(padme(4 + j.length));
  pt.set(cat(be(j.length, 4), j));
  const kbKey = await hkdf(hex(k.hk), hex(k.vault), 'xyz/keybook/v2', 32);
  // AAD＝M‖V‖设备ID‖序号‖随机段（56 字节）：分片名三段都受认证。
  const kbAad = (rand) => cat(magic, hex(k.vault), hex(k.device), be(k.seq, 8), rand);
  eq(k.name, 'kb/' + k.device + '-' + k.seq.toString(16).padStart(16, '0') + '-' + k.rand, 'keybook name');
  eq(hex(k.rand).length, 8, 'keybook rand bytes');
  const shard = cat(magic, hex(k.nonce), await seal(kbKey, hex(k.nonce), pt, kbAad(hex(k.rand))));
  eq(shard.length, k.length, 'keybook length');
  eq(await sha(shard), k.sha256, 'keybook sha256');
  const renamed = hex(k.rand); renamed[0] ^= 0x80;
  const kbDec = await subtle.importKey('raw', kbKey, 'AES-GCM', false, ['decrypt']);
  const opens = (aad) => subtle.decrypt({ name: 'AES-GCM', iv: hex(k.nonce), additionalData: aad, tagLength: 128 }, kbDec, shard.subarray(20)).then(() => true, () => false);
  eq(await opens(kbAad(hex(k.rand))), true, 'keybook opens under its own name');
  eq(await opens(kbAad(renamed)), false, 'keybook rejects renamed random segment');
  const doc = JSON.parse(k.json);
  const xyz = v.stream.find((s) => s.name === 'XYZ');
  assert.equal(doc.objects.length, 1, 'keybook objects');
  const o = doc.objects[0];
  eq(JSON.stringify([o.id, o.cek, o.size, o.sha256, o.chunks]),
    JSON.stringify([xyz.object_id, xyz.cek, 3, xyz.plaintext_sha256, [xyz.chunks[0].sha256]]), 'keybook object = XYZ');
  eq(Object.keys(doc).sort().join(), 'device,objects,retired_volumes,schema,seq,superseded,tombstones,vault,volumes', 'keybook keys');
  eq([doc.vault, doc.device, doc.seq].join(), [k.vault, k.device, k.seq].join(), 'keybook binding');
  const s2 = v.share_v2, hk = hex(s2.hk), y = (x) => xor(hex(x), hk);
  const pieces = [[hex(s2.x12), hex(s2.x13)], [y(s2.x12), hex(s2.x23)], [y(s2.x13), y(s2.x23)]];
  const shares = [];
  for (let i = 0; i < 3; i++) {
    const body = cat([2, i + 1], hex(s2.split_id), pieces[i][0], pieces[i][1]);
    shares.push(cat(body, hex((await sha(body)).slice(0, 8))));
    eq(toHex(shares[i]), s2.shares[i], 'share v2 #' + (i + 1));
  }
  eq(toHex(xor(shares[0].subarray(6, 38), shares[1].subarray(6, 38))), s2.hk, 'share v2 1+2');
  eq(toHex(xor(shares[0].subarray(38, 70), shares[2].subarray(6, 38))), s2.hk, 'share v2 1+3');
  eq(toHex(xor(shares[1].subarray(38, 70), shares[2].subarray(38, 70))), s2.hk, 'share v2 2+3');
  const s1 = v.share_v1, key1 = hex(s1.key), slope = hex(s1.slope);
  for (let x = 1; x <= 3; x++) eq(x + '-' + toHex(key1.map((b, i) => b ^ gmul(slope[i], x))), s1.shares[x - 1], 'share v1 #' + x);
  const xm = cat(utf8('XYZE'), hex('00000002')), body = cat(hex(v.xyze_v2_container.nonce),
    await seal(hex(v.xyze_v2_container.key), hex(v.xyze_v2_container.nonce), utf8(v.xyze_v2_container.plaintext), xm));
  eq(toHex(cat(xm, hex(await sha(body)), body)), v.xyze_v2_container.container, 'xyze container v2');
  // 答案比对的总数写死：少算、多算一项都失败（清单缺项、重复已在上面各自拒绝）。
  assert.equal(checks, 63, 'total answer checks');
  console.log('vault vectors (WebCrypto): ' + checks + ' checks passed');
}
module.exports = main;
if (require.main === module) main().catch((e) => { console.error(e); process.exitCode = 1; });
