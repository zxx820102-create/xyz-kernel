# 从写下一个愿到把心传下去

暖心页用 `xyz-hyper app`，星愿海门户用 `xyz-hyper heal`。两者各用自己的数据目录和随机密钥。

暖心页的 [HTTP 路由](../cmd/xyz-hyper/warm_app.go) 调用 [内核适配层](../kernel/care_weave.go)。它从当前愿还原一次动作需要的七拍上下文，模型拒绝就停止。愿、回应、回执和传给哪条愿由 `CareNodeState` 保存。重启后沿用同一份记录，重建模型不发积分。

## 三处旧源逐拍对照

Go 取自 `healing-src`。原有 45 个测试函数都迁到 [kernel/healing](../kernel/healing)，其中三条统计测试单列在 `metric_test.go`。Rust 取自 `lines/universe/crates/healing/src/lib.rs`，8 条测试只作对照。表里用测试名或前缀标明覆盖范围。

| Go 七拍与测试 | Rust 五站与测试 | 暖心页动作与测试 | 取谁为准 |
| --- | --- | --- | --- |
| Come 来 · TestCome | 无单独站 | 发愿人、回应人进入 · TestWarmWeave | Go 检查身份种类与空 ID。页面昵称不能证明真人身份 |
| Write 写 · TestWrite | Placed · stations_only_forward | 发愿，写入 open · TestWarmHTTPEthicsAndVoluntaryPass | Go 检查非空、500 字和 EthicsCheck，节点分配持久 ID |
| Seen 看见 · TestSeen | 无单独站，coldest_wish 测的是选愿 | 主动回应前登记看见 · TestWarmWeave | Go 禁止自看。浏览和刷新都不记作回应 |
| GiveHeart 送心 · TestGiveHeart | Caught · unreceipted_and_xyz_hearts_do_not_count | 回应进入 offered · TestWarmPWAFullHTTPE2EAndRestartPersistence | Go 要求先看见。沿用 Rust 的回执门槛，只有愿主感谢确认才进入 confirmed |
| Remember 记住 · TestRemember | Remembered · stations_only_forward | 写下就保存，重启仍可读 · TestWarmSelfDelayRestartAndNoCredit | 采用 Rust 的提前记住，Go 记原文，持久化由节点负责 |
| Return 回来 · TestReturn、TestLoop | Returned · heart_arrived_needs_a_human_heart | 愿主感谢时还原回应并检查 Return · TestWarmHON1WarmthIsHonestWithZeroRealHelps | 节点负责确认和奖励。模型里的 Completed 不单独计入页面 |
| PassOn 传下去 · TestPassOn、TestTrace、TestMetric | PassedOn · stations_only_forward 只测站序 | 自愿把已确认的心传给另一个节点的开放愿 · TestWarmWeavePassOnceAcrossRestart | Go 防自传、回传给直接赠者和重复使用，节点持久化 passed_to。新的回应仍需对方确认 |
| 自助自爱 · TestSelfNoteIsNotAHeart | 无对应站 | 给自己留一句 · TestWarmSelfDelayRestartAndNoCredit | 独立的 SelfNote，不产生心、事件、互助回执、积分或圈数 |
| EthicsCheck · TestEthics | guard · approved_sentences_pass_own_floor、hard_blacklist_blocks_rephrasings | 发愿、称呼、回应、感谢、传递附言、自留话 · TestWarmHTTPEthicsAndVoluntaryPass | 原样保留 Go 词表及检查。Rust 另有固定话术表，未改写或代替它 |

七拍顺序描述人的动作。页面只在主动提交时执行检查。一次传递会让来源愿记下目标 ID，并产生一个普通回应，失败不消耗来源。完整的多跳 Trace 留在 Go 模型内，页面持久化的是逐愿关系。旧版单机模拟回应仍沿用 `peer-` 称呼，跨节点使用节点 ID。跨节点身份真实性和同步冲突沿用原节点的边界。

## HEAL1 同步边界与合入条件

**HEAL1 必须与 SEC1 一起合入。** 未合入 SEC1 的旧版 HEAL1 单独运行时，`/p2p/sync` 不鉴权。本版已接入 [SEC1 的口令校验](LOCAL-APP-SECURITY.md)。验证跨机同步鉴权前，只在本机使用，不向局域网开放。

同步时，其他节点不能新增署名本节点的愿，也不能改写已有愿的作者。本节点只在愿处于 `open` 时接收回应。已有回应或已经确认的愿会保留原回应和回执。

**积分和爱指数的来源校验已落地（A2CODE）：** 同伴报的 `TimebankCredits` 与 `LoveIndex` 一律不并入；本机仅在首次通过作者 Ed25519 v2 签名核验（覆盖 `id`、`offer_by`、`helper_name`、`note`）的确认记录时自行计一次积分（`+1.0`）与温暖指数（`+0.68`），未过签或篡改帮助者署名的确认自动降级（见 `kernel/p2p_care_verify.go`、`kernel/p2p_care_merge.go` 与 `kernel/p2p_care_a2code_test.go`）。

## 给明天的自己

第一次用 `app` 启动时给出的本机口令链接打开；之后同一浏览器重启后可直接开原地址（见 [LOCAL-APP-SECURITY](LOCAL-APP-SECURITY.md)）。发愿后，尚无回应时可选「给自己留一句」。24 小时后回到原来的愿，点「读读我留的话」。期间即使收到他人回应，原有留言仍可读。已有人回应就不能新留。没有自动发送或后台定时任务。

- 只有回环连接、回环主机名、相同来源的发愿请求能拿到该愿的 HMAC 凭据。示例愿、同步来的愿和旧愿没有该凭据。凭据也用于确认自愿传递的来源。
- `/api/self` 在本机用 AES-GCM 封存原文和可读时刻，绑定该愿。浏览器的本地存储只保留凭据与密文。服务端按本机时钟判断是否到期。调系统时钟、共用浏览器配置或拿到本机密钥超出这道边界。
- `app` 可传数据目录或设 `XYZ_CARE_DATA_DIR`，默认用 `os.UserConfigDir()/xyz/warm-app`。密钥在其中的 `self-care/healing.key`。重启请用同一目录、浏览器配置及网址。清空浏览器存储、丢失密钥会让旧留言无法恢复。自留话不在 `/api/state`、P2P 或 `.xyz` 口袋备份里。

## 门户密钥和旧数据

[门户入口](../cmd/xyz-hyper/heal_portal.go) 的密钥用于私愿存储的 AES-GCM 认证，与 HTTP 访问口令分开。`heal` 固定使用当前用户主目录下的 `~/.xyz/heal`。首次打开时独占创建 `healing.key`，用系统随机源生成 32 字节。Unix 文件权限 0600，Windows 依赖用户目录 ACL。存在即复用，损坏、符号链接或权限不合格时停止。备份须保留匹配的密钥并限制访问。密钥丢失后新生成的密钥打不开原密文。

**升级前先停止旧服务，保留旧目录完整副本。** 旧默认位置是 `os.TempDir()/xyz-healing-portal-data`。只操作离线副本，另建空的目标目录。不要直接将旧私愿日志混入新目录。

- 已使用随机密钥的数据，连同原密钥一起恢复到受控目录。公开愿可单独复制 `public_wishes.jsonl`，重启后核对公开根。原门户的页面列表只保留本次进程的新增记录。
- 旧公开常量保护的私愿无法单靠旧认证标签核实来源。由数据主人先确认哪些记录可信。仅在离线副本中，按 `TestPortalOfflineRewrapSample` 演练的方法，用旧版派生方式打开副本的 `store`，按 `priv_wish/<ID>` 调 `GetPrivate`，逐条核对后用目标密钥调 `PutPrivate` 写回相同 ID。明文仅在内存处理，禁止把旧密钥装成新密钥。没有自动迁移或在线旧钥回退。
- 关闭后重开目标，逐条比对 ID、内容与条数，核实旧钥读不了新记录，确认 `~/.xyz/heal` 尚不存在后，将核验过的目标目录放到该位置，再启动 `heal`。如已存在，先停下核对，切勿覆盖。核对失败就停用目标，保留原副本和差异待核。新版本自留话的令牌不能由旧公开常量签发。

## 复核

```sh
go test -count=1 ./kernel/healing
go test -count=1 -run '^TestMergeRemoteStateProtectsLocalWishes$' ./kernel
go test -count=1 -run 'Test(Warm|Portal|HealingPortal)' ./kernel ./cmd/xyz-hyper
go test -count=1 ./...
```

`TestWarmRejectsTokenSignedWithPublicConstant` 用旧常量签发的凭据尝试写、读两次，均须返回 403，同一条愿的有效凭据须成功。`TestPortalRejectsRecordAuthenticatedWithPublicConstant` 单独覆盖真实私愿存储。`TestWarmSelfDelayRestartAndNoCredit` 用注入时钟验证到期前一纳秒和到期时刻，并实际解包检查自留话隔离。
