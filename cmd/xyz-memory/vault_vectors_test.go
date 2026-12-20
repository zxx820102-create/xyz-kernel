package main

// 心钥对象库 v2 的规格向量测试（docs/vault/HOW-TO-OPEN.md）。M1 只有规格和向量，
// 这里的参考实现都只在测试里，生产代码不变。

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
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
