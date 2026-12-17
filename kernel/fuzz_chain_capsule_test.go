package kernel

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// TT-11：用 138 亿年链的真实中文打胶囊，再从"外层校验之后"那一段开始 fuzz。
// 旧的 FuzzVerifyAndGunzipCapsule 喂的是随机字节，几乎全部死在魔数或外层 SHA-256，
// gunzip 之后的 JSON、版本、分支 DAG、Merkle 根、签名、blob 哈希、路径守卫一层都 fuzz 不到。

// sealCapsuleOuter 给任意 payload 套上合法外层：魔数 + gzip + 外层 SHA-256。
func sealCapsuleOuter(payload []byte) []byte {
	var gz bytes.Buffer
	w, _ := gzip.NewWriterLevel(&gz, gzip.BestSpeed)
	_, _ = w.Write(payload)
	_ = w.Close()
	comp := gz.Bytes()
	sum := sha256.Sum256(comp)
	out := make([]byte, 0, xyzHeaderSize+len(comp))
	out = append(out, xyzFileMagic[:]...)
	out = append(out, sum[:]...)
	return append(out, comp...)
}

// chainCapsulePayload 把链行打成一个真实的 .xyz 胶囊，返回外层校验通过后的 JSON payload。
func chainCapsulePayload(tb testing.TB, rows []chainRow) []byte {
	tb.Helper()
	store := NewContentBlobStore()
	layer := NewBaseCoWLayer("chain-1215", store)
	layer.Author = "tt11"
	for _, r := range rows {
		layer.Write("chain/"+r.key+".txt", []byte(r.from+"\t"+r.to+"\t"+r.what+"\n"))
	}
	out := filepath.Join(tb.TempDir(), "chain.xyz")
	if _, err := ExportCoWToCapsule(out, []*CoWLayer{layer}, store); err != nil {
		tb.Fatalf("pack chain: %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		tb.Fatal(err)
	}
	payload, err := verifyAndGunzipCapsule(raw)
	if err != nil {
		tb.Fatalf("verify own capsule: %v", err)
	}
	return payload
}

// FuzzGunzipAndHydrate 直接 fuzz 外层校验之后的那一段：payload 先被重新封上合法外层，
// 再走 verifyAndGunzipCapsule 和 importAndVerifyCapsuleBytes（JSON、版本、DAG、根、签名、blob、路径）。
// 不变量：不 panic；解压字节不超过 MaxDecompressedBytes；重封后的 payload 能原样解出；
// 导入成功时每条 overlay/whiteout 路径都过得了路径守卫。
func FuzzGunzipAndHydrate(f *testing.F) {
	rows := loadChainSample(f)
	// 种子取链子集前 20 行打出的真实胶囊（约 7KB）；整份 323 行（约 130KB）会把 go fuzz 引擎拖到几乎不出活。
	f.Add(chainCapsulePayload(f, rows[:20]))
	f.Add(chainCapsulePayload(f, rows[:3]))
	f.Fuzz(func(t *testing.T, payload []byte) {
		raw := sealCapsuleOuter(payload)
		out, err := verifyAndGunzipCapsule(raw)
		if err != nil {
			if len(payload) <= MaxDecompressedBytes {
				t.Fatalf("合法外层被拒：%v（payload %d 字节）", err, len(payload))
			}
			return
		}
		if len(out) > MaxDecompressedBytes {
			t.Fatalf("解压 %d 字节，超过上限 %d", len(out), MaxDecompressedBytes)
		}
		if !bytes.Equal(out, payload) {
			t.Fatalf("重封后解出的字节与原 payload 不同")
		}
		_, store, layers, err := importAndVerifyCapsuleBytes(raw)
		if err != nil {
			return
		}
		if store == nil || layers == nil {
			t.Fatalf("导入成功但 store/layers 为空")
		}
		for name, l := range layers {
			for p := range l.overlay {
				if _, e := SanitizeCapsulePath(p); e != nil {
					t.Fatalf("分支 %q 的 overlay 路径 %q 没过路径守卫：%v", name, p, e)
				}
			}
			for p := range l.whiteouts {
				if _, e := SanitizeCapsulePath(p); e != nil {
					t.Fatalf("分支 %q 的 whiteout 路径 %q 没过路径守卫：%v", name, p, e)
				}
			}
		}
	})
}

// 真实链胶囊必须能完整导入：这条保证 FuzzGunzipAndHydrate 的种子确实"合法"，不是作者口说。
func TestChainCapsuleSeedImportsFully(t *testing.T) {
	rows := loadChainSample(t)
	payload := chainCapsulePayload(t, rows)
	capObj, store, layers, err := importAndVerifyCapsuleBytes(sealCapsuleOuter(payload))
	if err != nil {
		t.Fatalf("真实链胶囊导入失败：%v", err)
	}
	if capObj.BlobCount == 0 || store.UniqueBlobs() == 0 {
		t.Fatalf("导入后没有 blob")
	}
	l, ok := layers["chain-1215"]
	if !ok {
		t.Fatalf("缺分支 chain-1215")
	}
	want := rows[0].from + "\t" + rows[0].to + "\t" + rows[0].what + "\n"
	got, _, ok := l.Read("chain/" + rows[0].key + ".txt")
	if !ok || string(got) != want {
		t.Fatalf("第一行读回不一致：%q vs %q", got, want)
	}
}

// BenchmarkPackChain：把链子集打成胶囊（blob 去重 + Merkle 根 + gzip + 外层 SHA-256 + 落盘）。
func BenchmarkPackChain(b *testing.B) {
	rows := loadChainSample(b)
	dir := b.TempDir()
	var raw int64
	for _, r := range rows {
		raw += int64(len(r.from) + len(r.to) + len(r.what) + 3)
	}
	b.SetBytes(raw)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		store := NewContentBlobStore()
		layer := NewBaseCoWLayer("chain-1215", store)
		for _, r := range rows {
			layer.Write("chain/"+r.key+".txt", []byte(r.from+"\t"+r.to+"\t"+r.what+"\n"))
		}
		if _, err := ExportCoWToCapsule(filepath.Join(dir, "chain.xyz"), []*CoWLayer{layer}, store); err != nil {
			b.Fatal(err)
		}
	}
}

// ---- 种子语料自检：把"含中文种子 ≥60""各 Fuzz ≥20 条""含引号/<>&/超长行"变成每次都跑的检查 ----

type fuzzSeed struct {
	dir     string
	file    string
	content []byte // 解码后的值；[]byte 种子若是合法外层，则取 gunzip 之后的内容
}

func hasHan(b []byte) bool {
	return strings.IndexFunc(string(b), func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0
}

// 本测试统计的四个单值 Fuzz 目标；它们的种子必须是 go fuzz v1 单值，这条要求不放宽。
var singleValueFuzzTargets = map[string]bool{
	"FuzzSanitizeCapsulePath":    true,
	"FuzzVerifyAndGunzipCapsule": true,
	"FuzzExecuteXYZLang":         true,
	"FuzzGunzipAndHydrate":       true,
}

func loadFuzzSeeds(t *testing.T) map[string][]fuzzSeed {
	t.Helper()
	root := filepath.Join("testdata", "fuzz")
	dirs, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("读 %s：%v", root, err)
	}
	all := map[string][]fuzzSeed{}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(root, d.Name()))
		for _, fe := range files {
			data, err := os.ReadFile(filepath.Join(root, d.Name(), fe.Name()))
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
			if lines[0] != "go test fuzz v1" {
				t.Fatalf("%s/%s 不是 go fuzz v1 种子文件", d.Name(), fe.Name())
			}
			if !singleValueFuzzTargets[d.Name()] {
				// 别的 Fuzz 目标（如 FuzzWALRoundTrip 是六个参数）本来就是多值种子；
				// 这里只统计本测试关心的单值目标，不对它们套单值规则。
				continue
			}
			if len(lines) != 2 {
				t.Fatalf("%s/%s 不是 go fuzz v1 单值种子", d.Name(), fe.Name())
			}
			var body string
			isBytes := false
			switch {
			case strings.HasPrefix(lines[1], "string(") && strings.HasSuffix(lines[1], ")"):
				body = lines[1][len("string(") : len(lines[1])-1]
			case strings.HasPrefix(lines[1], "[]byte(") && strings.HasSuffix(lines[1], ")"):
				body = lines[1][len("[]byte(") : len(lines[1])-1]
				isBytes = true
			default:
				t.Fatalf("%s/%s 值格式不认识：%.40q", d.Name(), fe.Name(), lines[1])
			}
			val, err := strconv.Unquote(body)
			if err != nil {
				t.Fatalf("%s/%s 反引号解码失败：%v", d.Name(), fe.Name(), err)
			}
			content := []byte(val)
			if isBytes && len(content) >= xyzHeaderSize {
				if inner, e := verifyAndGunzipCapsule(content); e == nil {
					content = inner
				} else if gr, e2 := gzip.NewReader(bytes.NewReader(content[xyzHeaderSize:])); e2 == nil {
					// 外层 SHA 故意写坏的种子：照样看里面的内容
					var buf bytes.Buffer
					_, _ = buf.ReadFrom(gr)
					if buf.Len() > 0 {
						content = buf.Bytes()
					}
				}
			}
			all[d.Name()] = append(all[d.Name()], fuzzSeed{d.Name(), fe.Name(), content})
		}
	}
	return all
}

func TestFuzzSeedCorpusHasChainChinese(t *testing.T) {
	all := loadFuzzSeeds(t)
	existing := []string{"FuzzSanitizeCapsulePath", "FuzzVerifyAndGunzipCapsule", "FuzzExecuteXYZLang"}
	totalHan := 0
	for _, name := range existing {
		seeds := all[name]
		han, quote, angle, long := 0, 0, 0, 0
		for _, s := range seeds {
			if hasHan(s.content) {
				han++
			}
			if bytes.ContainsAny(s.content, `"`) {
				quote++
			}
			if bytes.ContainsAny(s.content, "<>&") {
				angle++
			}
			if len(s.content) >= 4096 {
				long++
			}
		}
		t.Logf("%s：种子 %d 条，含中文 %d，含双引号 %d，含<>& %d，超长(≥4096B) %d", name, len(seeds), han, quote, angle, long)
		if len(seeds) < 20 {
			t.Errorf("%s 种子 %d 条，应 ≥20", name, len(seeds))
		}
		if quote < 1 || angle < 1 || long < 1 {
			t.Errorf("%s 缺类别：引号 %d <>& %d 超长 %d", name, quote, angle, long)
		}
		totalHan += han
	}
	t.Logf("三个既有 Fuzz 含中文种子合计 %d 条；FuzzGunzipAndHydrate 种子 %d 条", totalHan, len(all["FuzzGunzipAndHydrate"]))
	if totalHan < 60 {
		t.Errorf("含中文种子 %d 条，应 ≥60", totalHan)
	}
	if len(all["FuzzGunzipAndHydrate"]) < 1 {
		t.Errorf("FuzzGunzipAndHydrate 没有种子文件")
	}
}
