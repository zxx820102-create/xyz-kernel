package main

// 心钥对象库 v2 的规格向量测试（docs/vault/HOW-TO-OPEN.md）。M1 只有规格和向量，
// 这里的参考实现都只在测试里，生产代码不变。

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("bad hex %q: %v", s, err)
	}
	return b
}

func gcmFor(t *testing.T, key []byte) cipher.AEAD {
	t.Helper()
	blk, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCM(blk)
	if err != nil {
		t.Fatal(err)
	}
	return aead
}

// 外部锚点：RFC 5869 附录 A.1 和 Go 源码 crypto/cipher/gcm_test.go 里带 AAD 的 AES-256-GCM 用例。
// 两组答案都不是本仓库算的，用来证明本机的 HKDF-SHA256 和 AES-256-GCM 与公开答案一致。
func TestVaultAnchorsStdlib(t *testing.T) {
	okm, err := hkdf.Key(sha256.New, unhex(t, "0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b"),
		unhex(t, "000102030405060708090a0b0c"), string(unhex(t, "f0f1f2f3f4f5f6f7f8f9")), 42)
	if err != nil || hex.EncodeToString(okm) != "3cb25f25faacd57a90434f64d0362f2a2d2d0a90cf1a5a4c5db02d56ecc4c5bf34007208d5b887185865" {
		t.Fatalf("HKDF-SHA256 与 RFC 5869 A.1 不符: %x %v", okm, err)
	}
	aead := gcmFor(t, unhex(t, "feffe9928665731c6d6a8f9467308308feffe9928665731c6d6a8f9467308308"))
	nonce := unhex(t, "e1934f5db57cc983e6b180e7")
	pt := unhex(t, "73ed042327f70fe9c572a61545eda8b2a0c6e1d6c291ef19248e973aee6c312012f490c2c6f6166f4a59431e182663fcaea05a")
	ad := unhex(t, "0a8a18a7150e940c3d87b38e73baee9a5c049ee21795663e264b694a949822b639092d0e67015e86363583fcf0ca645af9f43375f05fdb4ce84f411dcbca73c2220dea03a20115d2e51398344b16bee1ed7c499b353d6c597af8")
	want := unhex(t, "fc1ae2b5dcd2c4176c3f538b4c3cc21197f79e608cc3730167936382e4b1e5a7b75ae1678bcebd876705477eb0e0fdbbcda92fb9a0dc58c8d8f84fb590e0422e6077ef")
	if got := aead.Seal(nil, nonce, pt, ad); !bytes.Equal(got, want) {
		t.Fatalf("AES-256-GCM 与 Go gcm_test 用例不符: %x", got)
	}
	if _, err := aead.Open(nil, nonce, want[:len(want)-1], ad); err == nil {
		t.Fatal("截掉 1 字节的密文竟然解开了")
	}
}

// ---- 以下按 docs/vault/vectors.json 逐条复现规格（参考实现只在测试里）----

const (
	vaultChunk   = 1 << 20
	vaultPadMin  = 4096
	objMagic     = "XYZO\x00\x00\x00\x02"
	keybookMagic = "XYZK\x00\x00\x00\x02"
)

type vaultVectors struct {
	Schema string     `json:"schema"`
	Padme  [][]*int64 `json:"padme"`
	HKDF   []struct {
		IKM    string `json:"ikm"`
		Salt   string `json:"salt"`
		Info   string `json:"info"`
		Length int    `json:"length"`
		OKM    string `json:"okm"`
	} `json:"hkdf"`
	Fingerprint struct {
		HK      string `json:"hk"`
		Vault   string `json:"vault"`
		Display string `json:"display"`
	} `json:"fingerprint"`
	Stream []struct {
		Name     string          `json:"name"`
		CEK      string          `json:"cek"`
		ObjectID string          `json:"object_id"`
		PlainHex json.RawMessage `json:"plaintext_hex"`
		GenLen   json.RawMessage `json:"plaintext_gen_len"`
		PlainSHA string          `json:"plaintext_sha256"`
		Padded   int             `json:"padded_len"`
		Chunks   []struct {
			Nonce  string `json:"nonce"`
			Len    int    `json:"len"`
			SHA256 string `json:"sha256"`
		} `json:"chunks"`
	} `json:"stream"`
	Keybook struct {
		HK     string `json:"hk"`
		Vault  string `json:"vault"`
		Device string `json:"device"`
		Seq    uint64 `json:"seq"`
		Rand   string `json:"rand"`
		Name   string `json:"name"`
		Nonce  string `json:"nonce"`
		JSON   string `json:"json"`
		Length int    `json:"length"`
		SHA256 string `json:"sha256"`
	} `json:"keybook_shard"`
	ShareV2 struct {
		HK      string    `json:"hk"`
		SplitID string    `json:"split_id"`
		X12     string    `json:"x12"`
		X13     string    `json:"x13"`
		X23     string    `json:"x23"`
		Shares  [3]string `json:"shares"`
	} `json:"share_v2"`
	ShareV1 struct {
		Key    string    `json:"key"`
		Slope  string    `json:"slope"`
		Shares [3]string `json:"shares"`
	} `json:"share_v1"`
	XYZE struct {
		Key       string `json:"key"`
		Nonce     string `json:"nonce"`
		Plaintext string `json:"plaintext"`
		Container string `json:"container"`
	} `json:"xyze_v2_container"`
}

func cat(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

func be64(v uint64) []byte { return binary.BigEndian.AppendUint64(nil, v) }

func xorBytes(a, b []byte) []byte {
	out := make([]byte, len(a))
	subtle.XORBytes(out, a, b)
	return out
}

func sha256Hex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// padme: Padmé（Nikitin 等 2019），先抬到至少 4096。
func padme(l int64) int64 {
	l = max(l, vaultPadMin)
	e := bits.Len64(uint64(l)) - 1
	mask := int64(1)<<(e-bits.Len64(uint64(e))) - 1
	return (l + mask) &^ mask
}

func streamNonce(i int, last bool) []byte {
	n := make([]byte, 12)
	binary.BigEndian.PutUint64(n[3:11], uint64(i))
	if last {
		n[11] = 1
	}
	return n
}

func streamSeal(t *testing.T, cek, oid, content []byte) [][]byte {
	p := make([]byte, padme(int64(len(content))))
	copy(p, content)
	aead, aad := gcmFor(t, cek), cat([]byte(objMagic), oid)
	var out [][]byte
	for off := 0; off < len(p); off += vaultChunk {
		end := min(off+vaultChunk, len(p))
		out = append(out, aead.Seal(nil, streamNonce(off/vaultChunk, end == len(p)), p[off:end], aad))
	}
	return out
}

func streamOpen(t *testing.T, cek, oid []byte, size int, chunks [][]byte) ([]byte, error) {
	aead, aad := gcmFor(t, cek), cat([]byte(objMagic), oid)
	var p []byte
	for i, c := range chunks {
		pt, err := aead.Open(nil, streamNonce(i, i == len(chunks)-1), c, aad)
		if err != nil {
			return nil, err
		}
		p = append(p, pt...)
	}
	if int64(len(p)) != padme(int64(size)) || bytes.Count(p[size:], []byte{0}) != len(p)-size {
		return nil, errors.New("padding")
	}
	return p[:size], nil
}

// 分片 AAD＝M‖V‖设备ID‖序号‖随机段：分片名三段全部受认证，改名就解不开（superseded 按名点名，名字不能可改）。
func keybookAAD(vault, device []byte, seq uint64, rnd []byte) []byte {
	return cat([]byte(keybookMagic), vault, device, be64(seq), rnd)
}

func keybookSeal(t *testing.T, hk, vault, device []byte, seq uint64, rnd, nonce []byte, j string) []byte {
	key, err := hkdf.Key(sha256.New, hk, vault, "xyz/keybook/v2", 32)
	if err != nil {
		t.Fatal(err)
	}
	pt := make([]byte, padme(int64(4+len(j))))
	binary.BigEndian.PutUint32(pt, uint32(len(j)))
	copy(pt[4:], j)
	return cat([]byte(keybookMagic), nonce, gcmFor(t, key).Seal(nil, nonce, pt, keybookAAD(vault, device, seq, rnd)))
}

func keybookOpen(t *testing.T, hk, vault, device []byte, seq uint64, rnd, raw []byte) (string, error) {
	key, _ := hkdf.Key(sha256.New, hk, vault, "xyz/keybook/v2", 32)
	if len(raw) < 8+12+16 || string(raw[:8]) != keybookMagic {
		return "", errors.New("magic")
	}
	pt, err := gcmFor(t, key).Open(nil, raw[8:20], raw[20:], keybookAAD(vault, device, seq, rnd))
	if err != nil {
		return "", err
	}
	if len(pt) < 4 {
		return "", errors.New("length")
	}
	n := int(binary.BigEndian.Uint32(pt))
	if 4+n > len(pt) || int64(len(pt)) != padme(int64(4+n)) || bytes.Count(pt[4+n:], []byte{0}) != len(pt)-4-n {
		return "", errors.New("length")
	}
	return string(pt[4 : 4+n]), nil
}

// 份额 v2：第 k 份的 A 片给序号较小的另一份，B 片给较大的。
func shareV2Split(hk, split, x12, x13, x23 []byte) [3][]byte {
	pieces := [3][2][]byte{{x12, x13}, {xorBytes(x12, hk), x23}, {xorBytes(x13, hk), xorBytes(x23, hk)}}
	var out [3][]byte
	for k := range out {
		b := cat([]byte{2, byte(k + 1)}, split, pieces[k][0], pieces[k][1])
		sum := sha256.Sum256(b)
		out[k] = append(b, sum[:4]...)
	}
	return out
}

func shareV2Recover(a, b []byte) ([]byte, error) {
	for _, s := range [][]byte{a, b} {
		sum := sha256.Sum256(s[:min(len(s), 70)])
		if len(s) != 74 || s[0] != 2 || s[1] < 1 || s[1] > 3 || !bytes.Equal(sum[:4], s[70:]) {
			return nil, errors.New("bad share")
		}
	}
	if a[1] == b[1] || !bytes.Equal(a[2:6], b[2:6]) {
		return nil, errors.New("same index or mixed split")
	}
	piece := func(s []byte, partner byte) []byte {
		smaller := byte(1) // 第 1 份的另两份是 2、3，较小的是 2；第 2、3 份较小的另一份都是 1
		if s[1] == 1 {
			smaller = 2
		}
		if partner == smaller {
			return s[6:38]
		}
		return s[38:70]
	}
	return xorBytes(piece(a, b[1]), piece(b, a[1])), nil
}

// §3、§11 的每项恰好一次。按输入逐项划掉，换序不影响结果。
func testVaultPadmeAndHKDF(t *testing.T, v vaultVectors, same func(string, string, string)) {
	pads := map[int64]bool{0: true, 1: true, 3: true, 4096: true, 4097: true, 5000: true,
		1048575: true, 1048576: true, 1048577: true, 5242880: true, 5242881: true}
	for i, p := range v.Padme {
		if len(p) != 2 || p[0] == nil || p[1] == nil || !pads[*p[0]] {
			t.Fatalf("padme[%d]: invalid or repeated input pair", i)
		}
		delete(pads, *p[0])
		same(fmt.Sprint("padme ", *p[0]), fmt.Sprint(padme(*p[0])), fmt.Sprint(*p[1]))
	}
	keys := map[string]int{"xyz/keybook/v2": 32, "xyz/manifest/v2": 32, "xyz/receipt/v2": 32, "xyz/fpr/v2": 8}
	for _, h := range v.HKDF {
		if n, ok := keys[h.Info]; !ok || h.Length != n {
			t.Fatalf("hkdf: invalid or repeated purpose/length %q/%d", h.Info, h.Length)
		}
		delete(keys, h.Info)
		okm, err := hkdf.Key(sha256.New, unhex(t, h.IKM), unhex(t, h.Salt), h.Info, h.Length)
		if err != nil {
			t.Fatal(err)
		}
		same("hkdf "+h.Info, hex.EncodeToString(okm), h.OKM)
	}
	if len(pads)+len(keys) != 0 {
		t.Fatalf("missing vectors: padme=%v hkdf=%v", pads, keys)
	}
}

func TestVaultVectorsJSON(t *testing.T) {
	raw, err := os.ReadFile(filepath.FromSlash("../../docs/vault/vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v vaultVectors
	if err := json.Unmarshal(raw, &v); err != nil || v.Schema != "xyz.vault.vectors.v2" {
		t.Fatalf("vectors.json: %v %q", err, v.Schema)
	}
	same := func(what, got, want string) {
		if got != want {
			t.Errorf("MISMATCH %s got=%s want=%s", what, got, want)
		}
	}
	testVaultPadmeAndHKDF(t, v, same)
	// §3：四个子钥、指纹、钥匙本必须出自同一把 HK、同一个库 ID。
	for _, h := range v.HKDF {
		if h.IKM != v.Keybook.HK || h.IKM != v.Fingerprint.HK || h.Salt != v.Keybook.Vault || h.Salt != v.Fingerprint.Vault {
			t.Fatalf("hkdf %s: ikm/salt must equal keybook_shard and fingerprint hk/vault (§3)", h.Info)
		}
	}
	fpr, _ := hkdf.Key(sha256.New, unhex(t, v.Fingerprint.HK), unhex(t, v.Fingerprint.Vault), "xyz/fpr/v2", 8)
	x := strings.ToUpper(hex.EncodeToString(fpr))
	same("fingerprint", x[0:4]+" "+x[4:8]+" "+x[8:12]+" "+x[12:16], v.Fingerprint.Display)
	testVaultStream(t, v, same)
	k := v.Keybook
	hk, vault, device, rnd := unhex(t, k.HK), unhex(t, k.Vault), unhex(t, k.Device), unhex(t, k.Rand)
	if len(rnd) != 8 {
		t.Fatalf("keybook rand: %d bytes, want 8", len(rnd))
	}
	same("keybook name", fmt.Sprintf("kb/%s-%016x-%s", k.Device, k.Seq, k.Rand), k.Name)
	shard := keybookSeal(t, hk, vault, device, k.Seq, rnd, unhex(t, k.Nonce), k.JSON)
	same("keybook length", fmt.Sprint(len(shard)), fmt.Sprint(k.Length))
	same("keybook sha256", sha256Hex(shard), k.SHA256)
	if j, err := keybookOpen(t, hk, vault, device, k.Seq, rnd, shard); err != nil || j != k.JSON {
		t.Errorf("keybook open: %v", err)
	}
	// 反例：分片名三段（设备 ID、序号、随机段）任改一位都必须解不开。
	if _, err := keybookOpen(t, hk, vault, device, k.Seq+1, rnd, shard); err == nil {
		t.Error("keybook opened under a different seq")
	}
	for i := range 8 {
		renamed := bytes.Clone(rnd)
		renamed[i] ^= 0x80
		if _, err := keybookOpen(t, hk, vault, device, k.Seq, renamed, shard); err == nil {
			t.Errorf("keybook opened after renaming random segment byte %d", i)
		}
	}
	otherDev := bytes.Clone(device)
	otherDev[15] ^= 1
	if _, err := keybookOpen(t, hk, vault, otherDev, k.Seq, rnd, shard); err == nil {
		t.Error("keybook opened under a different device")
	}
	// 钥匙本里登记的就是 XYZ 那个对象：id、cek、size、sha256、块名逐项一致。
	var doc struct {
		Objects []struct {
			ID, CEK, SHA256 string
			Size            int
			Chunks          []string
		} `json:"objects"`
	}
	if err := json.Unmarshal([]byte(k.JSON), &doc); err != nil || len(doc.Objects) != 1 {
		t.Fatalf("keybook objects: %v", err)
	}
	for _, s := range v.Stream {
		if o := doc.Objects[0]; s.Name == "XYZ" {
			same("keybook object = XYZ", fmt.Sprint(o.ID, o.CEK, o.Size, o.SHA256, o.Chunks),
				fmt.Sprint(s.ObjectID, s.CEK, 3, s.PlainSHA, []string{s.Chunks[0].SHA256}))
		}
	}
	testVaultShares(t, v, same)
	testVaultXYZE(t, v, same)
}

func vaultStreamInput(t *testing.T, size int, literal, gen json.RawMessage) []byte {
	t.Helper()
	var text *string
	if gen == nil && json.Unmarshal(literal, &text) == nil && text != nil && (*text == "" || *text == "58595a") {
		return unhex(t, *text)
	}
	var n int
	if literal != nil || size < vaultChunk || json.Unmarshal(gen, &n) != nil || n != size {
		t.Fatalf("stream: wrong plaintext source for %d bytes", size)
	}
	content := make([]byte, n)
	for i := range content {
		content[i] = byte(i % 251)
	}
	return content
}

func testVaultStream(t *testing.T, v vaultVectors, same func(string, string, string)) {
	need := map[string]struct{ size, chunks int }{
		"empty": {0, 1}, "XYZ": {3, 1}, "1MiB": {1048576, 1}, "1MiB+1": {1048577, 2},
	}
	same("stream count", fmt.Sprint(len(v.Stream)), fmt.Sprint(len(need)))
	seen := map[string]string{}
	for _, s := range v.Stream {
		want, ok := need[s.Name]
		if !ok || len(s.Chunks) != want.chunks {
			t.Fatalf("stream: invalid or repeated name/chunks %q/%d", s.Name, len(s.Chunks))
		}
		delete(need, s.Name)
		// §5：一把 CEK 只封一个对象一次。向量也照办：四个对象的 CEK、对象 ID 两两不同。
		for _, key := range []string{"cek " + s.CEK, "object_id " + s.ObjectID} {
			if prev, dup := seen[key]; dup {
				t.Errorf("stream %s reuses %s of %s (§5)", s.Name, key, prev)
			}
			seen[key] = s.Name
		}
		content := vaultStreamInput(t, want.size, s.PlainHex, s.GenLen)
		same(s.Name+" plaintext bytes", fmt.Sprint(len(content)), fmt.Sprint(want.size))
		same(s.Name+" plaintext sha256", sha256Hex(content), s.PlainSHA)
		same(s.Name+" padded", fmt.Sprint(padme(int64(len(content)))), fmt.Sprint(s.Padded))
		chunks := streamSeal(t, unhex(t, s.CEK), unhex(t, s.ObjectID), content)
		if len(chunks) != len(s.Chunks) {
			t.Fatalf("%s: %d chunks, want %d", s.Name, len(chunks), len(s.Chunks))
		}
		for i, c := range chunks {
			same(fmt.Sprintf("%s chunk %d nonce", s.Name, i), hex.EncodeToString(streamNonce(i, i == len(chunks)-1)), s.Chunks[i].Nonce)
			same(fmt.Sprintf("%s chunk %d len", s.Name, i), fmt.Sprint(len(c)), fmt.Sprint(s.Chunks[i].Len))
			same(fmt.Sprintf("%s chunk %d sha256", s.Name, i), sha256Hex(c), s.Chunks[i].SHA256)
		}
		got, err := streamOpen(t, unhex(t, s.CEK), unhex(t, s.ObjectID), len(content), chunks)
		if err != nil || !bytes.Equal(got, content) {
			t.Errorf("%s: open: %v", s.Name, err)
		}
		if len(chunks) > 1 {
			if _, err := streamOpen(t, unhex(t, s.CEK), unhex(t, s.ObjectID), len(content), chunks[:len(chunks)-1]); err == nil {
				t.Errorf("%s: truncated object opened", s.Name)
			}
			swapped := append([][]byte{chunks[1], chunks[0]}, chunks[2:]...)
			if _, err := streamOpen(t, unhex(t, s.CEK), unhex(t, s.ObjectID), len(content), swapped); err == nil {
				t.Errorf("%s: reordered object opened", s.Name)
			}
		}
	}
}

func testVaultShares(t *testing.T, v vaultVectors, same func(string, string, string)) {
	s2 := v.ShareV2
	hk := unhex(t, s2.HK)
	shares := shareV2Split(hk, unhex(t, s2.SplitID), unhex(t, s2.X12), unhex(t, s2.X13), unhex(t, s2.X23))
	for i, s := range shares {
		same(fmt.Sprint("share v2 #", i+1), hex.EncodeToString(s), s2.Shares[i])
	}
	for _, pair := range [][2]int{{0, 1}, {0, 2}, {1, 2}, {2, 0}} {
		got, err := shareV2Recover(unhex(t, s2.Shares[pair[0]]), unhex(t, s2.Shares[pair[1]]))
		if err != nil || !bytes.Equal(got, hk) {
			t.Errorf("share v2 recover %v: %v", pair, err)
		}
	}
	typo := unhex(t, s2.Shares[1])
	typo[10] ^= 1
	if _, err := shareV2Recover(unhex(t, s2.Shares[0]), typo); err == nil {
		t.Error("share v2 accepted a changed byte")
	}
	s1 := v.ShareV1
	key, slope := unhex(t, s1.Key), unhex(t, s1.Slope)
	for idx := byte(1); idx <= 3; idx++ {
		y := make([]byte, 32)
		for i := range y {
			y[i] = key[i] ^ gfMul(slope[i], idx)
		}
		same(fmt.Sprint("share v1 #", idx), fmt.Sprintf("%d-%x", idx, y), s1.Shares[idx-1])
	}
	for _, pair := range [][2]int{{0, 1}, {0, 2}, {1, 2}} {
		got, err := recoverKey2Of3(s1.Shares[pair[0]], s1.Shares[pair[1]])
		if err != nil || !bytes.Equal(got[:], key) {
			t.Errorf("share v1 recover %v: %v", pair, err)
		}
	}
}

func testVaultXYZE(t *testing.T, v vaultVectors, same func(string, string, string)) {
	x := v.XYZE
	magic := []byte("XYZE\x00\x00\x00\x02")
	nonce := unhex(t, x.Nonce)
	body := cat(nonce, gcmFor(t, unhex(t, x.Key)).Seal(nil, nonce, []byte(x.Plaintext), magic))
	outer := sha256.Sum256(body)
	same("xyze container", hex.EncodeToString(cat(magic, outer[:], body)), x.Container)
	c := unhex(t, x.Container)
	pt, err := gcmFor(t, unhex(t, x.Key)).Open(nil, c[40:52], c[52:], c[:8])
	if err != nil || string(pt) != x.Plaintext {
		t.Errorf("xyze open: %v", err)
	}
}
