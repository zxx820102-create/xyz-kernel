package main

import (
	"bytes"
	"encoding/hex"
	"path/filepath"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// 旧库固定样本：一把 owner.key 和一个由当时的生产代码 seal 出来的 XYZE 容器 v2 卷（内装 xyz.memory.v1），
// 字节写死在这里。以后每一期都必须照旧读出同样的字节（心钥 M1 起的硬要求）。
const (
	v1FixedKeyHex = "112233445566778899aabbccddeeff112233445566778899aabbccddeeff1122"
	v1FixedVolHex = "58595a4500000002c80f302d5bf0b01f07abccb2c8db208d56a9314ed77ae2a86ca7e8e1c2c1563dcc00d3433f7e414a50728c5c505d66089b69c43270970138d77fbe862c22af700e1dfc542e1f3ac6ca339de4cc7335f1093d917ee5f31c4d501586b2a8b960dc2bb7485c16c5f4ddbb2cbe37f36768e09f111afe4e1ed8b42b26926bd7f408d79185e46e0b3aa04f14d9c03c09e2a1d266de981ad6479162b97a345212aa66cb256cc51bd01b09b35916a02ad994d12f53522369be189f776fec3d4ace68358c60fc2d1b76bebdeca4e6188309999ecf509e4afe45be4d98586338ac267f34c34bad52f8d1d600fa6fc944973ee31484e97f3d7e6c09c1ce10dfb89aced60bf53c7004223b06d01a0d17026828f5972e045ab01f7f36859dfe54443bd923d969e6bd61095762ab5712aaaa99f2e47c44f0dec2f7fbf54aa3cf73cf199a0e413c0a26eb7a2845b62fbb159de38f244732afec15210cf35e5016da17fc0ae5fb3a311dae7ec87072a2e2c6a8972db1774b98d347d260c428ba177abf23c330515ae76c931b88f99f6db8319a81c7ed6194222c43f5b686afa96e8135549b6639dba56de982515db3c3cba7af39ba15608202b187a3b4058b781d7fcdf7a05bf53ed928f753bb04d0f2eca8eb3b74fcba22020ee54be7531eeda7244343e03452203fc533952a242ff9518ea5e7c1b1c26fde68c8e23c51d81fe58be734951dac1eab48983887509f246cd01915fac7bc4f11159c2da3540fe7c97b2ed7aa8879d385781337d7b328f403a2556ba9d5e7d3c46f945d4c83394d3923e31a3f2c1ecc05d321b6c573e8df866abce391e8658fc77b32d0ff17ab1d5b036f7024fb906531d91b0c3f57a401b801f1a0e47803c81220d6aa2a34ec5e73c13c4faa0bdaa262d277bc074b4add2ef7ba9fd452b9b7e233058af3197eda570a77a9937b8367ed89352f6361b8ef05c323f29e4043fd27a7c59da947eddfec2b16fecdd868609c1c9b2ef3ae764c36c703dee5d02161c0dd589f84aaa16a81da50c13d55d32fa6376c513e475488d7609e43395305f44c74aa727e253ca3e302517f73910815615212d7e0e9459a4f889d9f39b6841a90be1e81a9b0dc4ac8e9c87ea01496ad5753286abaa2b42d120a89ae5613c8e71f6c4c8b106cd68d680b0c5f070ebce7e2bcd6342529235fc2db1041404a2e4680c17cb725903895bb021514da63557c2b0d6216e07ba0f6f28315b3"
	v1FixedJSON   = "{\"schema\":\"xyz.memory.v1\",\"records\":[{\"id\":\"46b5cc58e885683ac28e60d58b2467855a8a5222ca7e7bd54f0d8a11691f44c3\",\"role\":\"note\",\"source\":\"fixture\",\"source_sha256\":\"f6f4346cdfe3746142e1f7916b6caca58a08b78697362a43cfa668d8f07014f4\",\"text\":\"心钥固定样本：旧卷要一直读得出来。\",\"visibility\":\"private\"}]}"
)

func TestVaultV1FixedSamplesReadable(t *testing.T) {
	dir := t.TempDir()
	keyPath, vault := filepath.Join(dir, "owner.key"), filepath.Join(dir, "vault")
	key, vol := unhex(t, v1FixedKeyHex), unhex(t, v1FixedVolHex)
	if err := writePrivateBytes(keyPath, key); err != nil {
		t.Fatal(err)
	}
	got, err := loadKey(keyPath)
	if err != nil || !bytes.Equal(got[:], key) {
		t.Fatalf("旧 owner.key 读不出原样: %v", err)
	}
	if err := core.MkdirPrivate(vault); err != nil {
		t.Fatal(err)
	}
	volPath := filepath.Join(vault, "vol-20261221T000000Z-00000000.xyze")
	if err := writePrivateBytes(volPath, vol); err != nil {
		t.Fatal(err)
	}
	raw, err := openMemory(volPath, got)
	if err != nil || string(raw) != v1FixedJSON {
		t.Fatalf("旧卷读出的字节变了: %v %q", err, raw)
	}
	rows, _, _, err := loadAllVolumeRecords(vault, got)
	if err != nil || len(rows) != 1 {
		t.Fatalf("多卷读取不认旧卷: %v %d", err, len(rows))
	}
	for _, r := range rows {
		if r["text"] != "心钥固定样本：旧卷要一直读得出来。" || r["visibility"] != "private" {
			t.Fatalf("旧卷记录内容变了: %v", r)
		}
	}
	got[0] ^= 1
	if _, err := openMemory(volPath, got); err == nil {
		t.Fatal("错钥匙竟然打开了旧卷")
	}
	if hex.EncodeToString(vol[:8]) != "58595a4500000002" {
		t.Fatal("固定样本不是 XYZE 容器 v2")
	}
}
