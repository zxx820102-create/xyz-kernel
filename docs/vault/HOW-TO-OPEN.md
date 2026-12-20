# HOW-TO-OPEN：心钥对象库 v2 怎么打开（字节布局与向量）

> 候选措辞。本页的说明文字是候选措辞，等 Zack 看过再定；字节布局、算法和向量不是措辞，以本页与 `docs/vault/vectors.json` 为准。

状态：2026-12 冻结（心钥第 1 期 M1）。M2 起写进库里的字节都按本页，以后必须一直读得出来。
规矩：改格式只能升版本号（magic 末字节、schema 名、info 串里的 v2），旧版说明永远不删；新程序必须能读所有旧版。
不在本页冻结的，第 10 节逐条列出，别照着猜。

## 0 三个名字别弄混
| 名字 | 认法 | 里面是什么 | 状态 |
|---|---|---|---|
| XYZE 容器 v2（现行加密卷，计划里叫"旧 v1 卷"） | magic `58 59 5a 45 00 00 00 02` | 一个 xyz-v2-universal 胶囊 JSON，其中 `memory/records.json` 是 xyz.memory.v1 记录 | 现行，只读兼容，见第 9 节 |
| 对象库 v2（本页） | 库目录里的 `vault-id`、`c/`、`kb/` | 任意文件的加密块和钥匙本分片 | 本页冻结 |
| 记录卷 v2 | magic `58 59 5a 45 00 00 00 03`，schema xyz.memory.v2 | 加密索引卷（记录＋objects[]） | 预留，M6/M7 再定 |

## 1 通用约定
- 多字节整数一律大端。十六进制一律小写，无前缀、无分隔。
- 对象 ID、记录 ID、卷 ID、设备 ID、库 ID：各 16 字节，来自操作系统的密码学随机数；文字形式是 32 个十六进制字符。
- AES-256-GCM（NIST SP 800-38D）：钥匙 32 字节，nonce 12 字节，认证标签 16 字节接在密文后面（"密文"总指 密文‖标签）。
- SHA-256（FIPS 180-4）。HKDF-SHA256（RFC 5869）：先 Extract 后 Expand；salt 为空时按 RFC 用 32 个 0x00。
- 本页所有算法在 Go 标准库里都有（crypto/aes、crypto/cipher、crypto/sha256、crypto/hkdf），浏览器 WebCrypto 也都有。

## 2 库目录
```
<库目录>/
  vault-id            库 ID：32 个十六进制字符＋一个换行（共 33 字节），明文
  c/<h 前 2 位>/<h>    加密块；h＝该块文件全部字节的 SHA-256（64 位十六进制）
  kb/<设备ID>-<序号>-<随机>  钥匙本分片，写好不改
```
- 读 vault-id：文件必须正好 33 字节，前 32 字节是小写十六进制字符，第 33 字节是 0x0a（\n）；不是这样就当损坏（没有换行的 32 字节文件也算损坏）。解码得 16 字节，下文记作 V。
- 分片名：设备 ID 32 位十六进制；序号写成 16 位十六进制（补零，字典序即数值序，每台设备从 1 起；v2 能写的范围是 1 ≤ 序号 ≤ 9007199254740991，即 2^53−1，和 JSON 里的 seq 一致）；随机是 8 字节随机数的 16 位十六进制。三段都进分片的 AAD（第 6 节），改名就解不开。
- 同一目录里以后还会有记录卷、期望清单（第 10 节），读的程序遇到不认识的文件就跳过。

## 3 心钥（HK）与子钥
HK 是 32 字节随机数。用文件交付 HK 时，那个文件必须是普通文件（按 lstat 判断：符号链接、目录、设备、管道都拒绝），并且恰好含 32 个原始字节；长度不符或全部为 0x00 都要拒绝。读者不做十六进制解码，也不裁掉空白或换行。第 32 字节即使是 0x0a 也属于钥匙。

所有子钥：`HKDF-SHA256(IKM=HK, salt, info, L)`。
| info（ASCII） | salt | L | 用途 |
|---|---|---|---|
| `xyz/keybook/v2` | V | 32 | 钥匙本分片的 AES-256-GCM 钥匙 |
| `xyz/manifest/v2` | V | 32 | 期望清单的 HMAC-SHA256 钥匙（第 2 期用） |
| `xyz/receipt/v2` | V | 32 | 删除回执的 HMAC-SHA256 钥匙（M8 用） |
| `xyz/fpr/v2` | V | 8 | HK 指纹 |
- 指纹：8 字节转成 16 个**大写**十六进制字符，每 4 个一组、组间一个空格，例如 `8930 D435 F77A ACD7`。salt 和其他子钥一样是库 ID，所以核对指纹要有 vault-id 文件（它是明文，随每处完整库存放）。
- `xyz/share-id/v2`、`xyz/sign/v2` 两个 info 串保留，未定义，不得另作他用。

## 4 Padmé 补齐
对象、钥匙本分片的明文一律补到 `P(L)`：先 `L ← max(L, 4096)`；令 `E = ⌊log2 L⌋`，`S = ⌊log2 E⌋ + 1`，`m = 2^(E−S) − 1`；`P(L) = (L + m) 按位与 非 m`（向上取到 2^(E−S) 的整数倍）。补的字节全是 0x00，读的时候必须检查。
出处：Nikitin 等，"Reducing Metadata Leakage from Encrypted Files and Communication with PURBs"，PETS 2019。它只是长度编码，不是密码学原语。

## 5 对象：STREAM 分块
每个对象一把随机 CEK（32 字节）、一个随机对象 ID（16 字节，记作 O）。**一把 CEK 只封这一个对象这一次；重写、修复、迁移都换新 CEK（和新对象 ID），不得复用。** 下面的块 nonce 是 0、1、2… 的计数，同一把 CEK 内不重复全靠这一条；同钥同 nonce 封两次，GCM 会泄露两段明文的异或，还能被伪造。对象内容 C 长 N 字节，原样，不转码、不裁剪。
1. 补齐：`B = C ‖ 0x00 × (P(N) − N)`。
2. 分块：B 每 1,048,576 字节（1 MiB）一块，最后一块可以短（至少 1 字节）。共 n ≥ 1 块。B 正好是 1 MiB 整数倍时，最后一个满块就是末块，不另加空块。
3. 第 i 块（i 从 0 起）：
   - nonce（12 字节）＝ i 写成 11 字节大端 ‖ 末块标志 1 字节（i = n−1 时 0x01，否则 0x00）；
   - AAD（24 字节）＝ `58 59 5a 4f 00 00 00 02`（ASCII "XYZO" 加版本 2）‖ O；
   - 块文件 ＝ AES-256-GCM(CEK, nonce, 第 i 块明文, AAD) 的输出（密文‖标签），没有文件头。
4. 块名：`c/<h[0:2]>/<h>`，h ＝ SHA-256(块文件)。
5. 调换块的顺序、截掉末块、把别的对象的块混进来，GCM 校验都会失败。构造出处：Hoang、Reyhanitabar、Rogaway、Vizár，"Online Authenticated-Encryption and its Nonce-Reuse Misuse-Resistance"，CRYPTO 2015（STREAM）。
CEK、N、C 的 SHA-256 和块名列表只记在钥匙本分片里（第 6 节）。同一个文件存两次得到两个对象，不去重。

## 6 钥匙本分片
文件 ＝ `58 59 5a 4b 00 00 00 02`（ASCII "XYZK" 加版本 2，记作 M）‖ nonce（12 字节随机）‖ AES-256-GCM 密文。
- 钥匙：`HKDF-SHA256(HK, V, "xyz/keybook/v2", 32)`。
- AAD（56 字节）＝ M ‖ V ‖ 设备 ID（16 字节）‖ 序号（8 字节大端）‖ 随机段（8 字节）。三样都取自分片名，所以分片名整个受认证：把分片改个名（哪怕只改随机段）就解不开，当损坏。这样 superseded 按名点到的分片，换个名字放回来也逃不掉。
- nonce 每片随机 96 位，整库同一把钥匙：同一库的分片总数必须远低于 2^32（NIST SP 800-38D §8.3），压实工具不得无限造片。
- 明文 ＝ J 的字节长度（4 字节大端）‖ J ‖ 0x00 补齐，总长 ＝ P(4 + |J|)。
- J 是 UTF-8 JSON 对象，下面 9 个键必须都有、不重复：
```
{"schema":"xyz.keybook.v2","vault":"<V>","device":"<设备ID>","seq":<序号>,
 "objects":[{"id":"<O>","cek":"<64 位十六进制>","size":<N>,"sha256":"<C 的 SHA-256>","chunks":["<h0>","<h1>",…]}],
 "volumes":[{"id":"<卷ID>","sha256":"<卷文件 SHA-256>","key":"<卷钥匙 64 位十六进制>"}],
 "tombstones":[{"record":"<记录ID>","object":"<O 或空串>"}],
 "retired_volumes":[{"id":"<卷ID>","key_sha256":"<卷钥匙的 SHA-256>"}],
 "superseded":["kb/<被本片取代的分片名>",…]}
```
- 另保留两个可选键：`receipts`（删除回执，M8 定形状）、`bequest_key`（遗赠用的 LK，第 3 期定形状）。v2 读者遇到这两个键要接受，内容先不解释；出现其他任何键当损坏。
- 根对象和各数组中的对象都按上图逐层核对。键名区分大小写，顺序不限。必填键各出现一次，值不能为 `null`，空数组写 `[]`。两个可选键只允许在根对象各出现至多一次，其值可为任意 JSON，内部不作上述检查。
- vault、device、seq 必须和 vault-id 文件、分片名一致，否则当损坏。seq 从 1 起，size 从 0 起。两者只用无符号十进制 JSON 整数，不带小数点或指数，上限都是 2^53−1。
- 本节冻结的是：文件布局、钥匙派生、AAD、明文分帧和补齐、上面各字段的形状。多片怎么合并、写入顺序，见第 10 节（M3 冻结）。

## 7 打开一个对象（一步一步）
1. 读 vault-id 得 V；用 HK 算钥匙本钥匙。
2. 解开 kb/ 下的分片，找到对象 O 的 cek、size、sha256、chunks（只有一片时直接用；多片合并见第 10 节）。
3. 先由 size 算出块数 `n = ⌈P(size) / 1048576⌉`。chunks 的项数不等于 n 就报“损坏”。再按顺序取块，清单列出的文件不在才报“还没同步完”。每个文件的字节数必须等于第 5 节对应的明文块长加 16，且 SHA-256 必须等于块名，否则报“损坏”。
4. 按第 5 节逐块解密（最后一块用末块标志 0x01），拼起来得 B；|B| 必须等于 P(size)，size 之后必须全是 0x00。
5. C ＝ B 的前 size 字节，SHA-256(C) 必须等于 sha256。任何一步不对都报错，不输出半截内容。

## 8 纸份额 v2（2-of-3，成对异或）
做法（复制式秘密分享，Ito、Saito、Nishizeki 1987）：对每一对 (i, j)（i < j）独立取 32 字节随机数 x_ij，令 y_ij ＝ x_ij ⊕ HK；第 i 份拿 x_ij，第 j 份拿 y_ij。
每份 74 字节：
| 偏移 | 长 | 内容 |
|---|---|---|
| 0 | 1 | 版本 0x02 |
| 1 | 1 | 序号 1、2、3 |
| 2 | 4 | split ID（每次出份额随机取，三份相同） |
| 6 | 32 | 片 A：给序号较小的另一份配对用 |
| 38 | 32 | 片 B：给序号较大的另一份配对用 |
| 70 | 4 | 校验 ＝ SHA-256(前 70 字节) 的前 4 字节 |
- 即：第 1 份 ＝ x12、x13；第 2 份 ＝ y12、x23；第 3 份 ＝ y13、y23。
- 恢复：两份的版本、校验都对，序号不同，split ID 相同；第 a 份里配 b 的那片 ⊕ 第 b 份里配 a 的那片 ＝ HK。再算第 3 节的指纹和纸上印的比。
- 校验不对就指出是哪一份；split ID 不同就说明混用了两轮份额，都不得输出钥匙。
- 份额抄在纸上的文字编码（十六进制分组或字表）未冻结，见第 10 节。

## 9 旧格式（仍然要能读）
**XYZE 容器 v2**（现行 vault/vol-*.xyze 和单卷）：`magic(8) ‖ SHA-256(nonce‖密文)(32) ‖ nonce(12) ‖ AES-256-GCM 密文`，magic ＝ `58 59 5a 45 00 00 00 02`，AAD ＝ magic，钥匙 ＝ owner.key。明文是胶囊 JSON（format_version "xyz-v2-universal"，见 docs/XYZ-FORMAT-SPEC-v2.md）；记录在分支 memory 的 overlay 路径 `memory/records.json` 指向的 blob 里，blob 键是内容的 SHA-256。
**owner.key**：正好 32 字节的原始钥匙文件（权限 0600），不能全 0。
**旧份额 v1（Shamir 2-of-3，GF(2^8)）**：文字形式 `<x>-<64 位十六进制 y>`，x ∈ {1,2,3}。域多项式 x^8+x^4+x^3+x+1（0x11b）。逐字节 y ＝ key ⊕ (slope · x)。任两份 (x1,y1)、(x2,y2)：key ＝ y1·l1 ⊕ y2·l2，l1 ＝ x2/(x1⊕x2)，l2 ＝ x1/(x1⊕x2)（GF(2^8) 乘除）。
三样都有向量（vectors.json 的 xyze_v2_container、share_v1）。

## 10 未冻结（后续里程碑再定，定了再写进本页）
- 记录卷 v2（magic …03、xyz.memory.v2、said_at、added_at、objects[]）：M6、M7。
- 钥匙本多片合并（M3）：SPEC-final §4 的草案是——读能到的所有存放处的全部分片；被任何分片 superseded 列出的分片忽略；CEK 表 ＝ objects 并集减去 tombstones 里的对象；卷清单 ＝ volumes 并集减去 retired_volumes；记录按 tombstones 的记录 ID 过滤；写入顺序 块 → 记录卷 → 钥匙本分片（分片是提交点）。同一 ID 在两片里内容不同怎么办、压实、"可能被回滚"的高水位，都等 M3、M8 的测试定稿后再冻结。
- 份额抄写编码（十六进制分组、2048 字表编码）、口令包文件（PBKDF2 参数）：M4、M5。
- 期望清单 manifest-<设备ID>、删除回执、遗赠本、名片：第 2、3 期。
- 多个 vol-*.xyze 的合并顺序和 forget-receipts 的含义（旧格式的完整说明）：M9 迁移前补齐。
- 随库放的 HOW-TO-OPEN.txt 副本：M9。

## 11 向量与第二种实现
- `docs/vault/vectors.json`：Padmé、四个 HKDF 子钥、指纹、四个 STREAM 对象（0 B、3 B、1 MiB、1 MiB+1，后两个的内容是第 i 字节 ＝ i mod 251）、一片钥匙本分片、份额 v2、份额 v1、XYZE 容器 v2。输入全写成十六进制或生成规则，不依赖仓库里的文本文件。
- 下面三组各自允许换序，每个指定输入必须恰好出现一次，不增不减。四个 STREAM 对象照第 5 节各用一把 CEK、各一个对象 ID，两两不同；钥匙本分片里登记的那个对象就是 `XYZ`（id、cek、size、sha256、块名与它逐项一致）。这些钥匙和 ID 是公开的测试值，只用于核算；真实库里每个对象都必须各自随机生成。
  - `padme` 每项是 `[输入字节数, 补齐后字节数]`。输入为 0、1、3、4096、4097、5000、1048575、1048576、1048577、5242880、5242881。
  - `hkdf` 必须覆盖第 3 节表中四个 info 和各自对应的输出字节数 L。
  - `stream` 按名称核对实际输入字节数和块数。`empty` 为 0 字节、1 块，`XYZ` 为 3 字节、1 块，两者用 `plaintext_hex`（分别为 `""` 和 `"58595a"`）。`1MiB` 为 1048576 字节、1 块，`1MiB+1` 为 1048577 字节、2 块，两者用 `plaintext_gen_len`，从 i = 0 起生成。未用的输入字段必须省略。
- Go：`go test ./cmd/xyz-memory -run 'TestVaultAnchorsStdlib|TestVaultVectorsJSON'`（前者核 RFC 5869 和 Go 源码里的 GCM 公开答案）。
- Node（WebCrypto，第二种底层密码库）：`node verifiers/web/vault-vectors.cjs`（CI 里随 `verifiers/web/vectors.cjs` 一起跑）。
- 旧库固定样本：`TestVaultV1FixedSamplesReadable` 把一把 owner.key 和一个由现行生产代码封好的 XYZE 容器 v2 卷的字节写死，每期都必须照旧读出同样的字节。
- 上面两份实现出自同一作者。第三种实现由非作者（Codex）只凭本页和 vectors.json 独立写成（见提交说明）；本页或向量每换一版，都要用新版重跑一遍。

### Go 工具链兼容性补记（不影响库格式）

补充本期 go 指令升到 1.26 那个提交的 GODEBUG 清单（清单按补丁版本列，以 `go version -m` 显示的 DefaultGODEBUG 为准）。在 Go 1.26.12 和 1.27.3 上，go.mod 的 `go 1.22` 改成 `go 1.26` 后，`httpservecontentmaxranges` 从兼容值 1 恢复为默认值 200。未另设 GODEBUG 时，`net/http` 的 ServeContent、ServeFile 和 FileServer 等会忽略超出此段数的 Range 请求头。这个设置回移到了 Go 1.26.9 和 1.27.2。`tracebacklabels` 在 1.26 引入，默认值到 1.27 才改变。见 [Go 兼容性说明](https://go.dev/doc/godebug) 和 [版本默认值表](https://go.dev/src/internal/godebugs/table.go)。
