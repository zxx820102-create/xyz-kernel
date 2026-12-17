# trials/ — 盲测（xyz-hyper trial）

English: `xyz-hyper trial` runs pre-registered, blinded A/B tests (optionally with an A/A control) on **software, interface, wording and flows only**. A seeded permutation test (standard library only) decides, by opaque labels. **No medical or therapeutic efficacy trials are run here.**

## 不做医疗疗效试验（先看这条）

这里只测软件、界面、文字、流程（例如两版暖心页、两种说法、两种入门路径）。**不做任何医疗疗效试验**：那需要伦理审批，归维护者决定。评分者给的是"好读/好懂/愿不愿用"这类读数，不是健康结果；模拟人的话不算真人反馈。

## 四步

```bash
xyz-hyper trial register --spec spec.json              # 预注册：打印公开 spec 的 sha256，请另记一份
xyz-hyper trial assign   --id X --seed N                # 两版贴成 X1/X2…（有 A/A 时多一个孪生标签）
xyz-hyper trial analyze  --id X --scores scores.tsv     # 只按标签算；不读钥匙；perms/perm_seed 取自预注册的公开 spec，命令行不能改
xyz-hyper trial unblind  --id X --ledger-head H         # 结论写下后才肯揭盲；H 必填
xyz-hyper trial verify   --id X --ledger-head H         # 核账、spec、labels、结论是否一致（analyze 之后 H 必填）
```

`--root DIR` 指定放 `trials/<id>/` 的根（默认当前目录）。

## spec.json

```json
{
  "id": "warm-page-390",
  "hypothesis": "暖心页 390 宽修后比修前更好读",
  "primary_readout": "评分者 1-7 分的可读性",
  "n_per_arm": 20,
  "win_rule": {"direction": "higher_better", "alpha": 0.05, "min_effect": 0.5, "text": "p<alpha 且差值>=min_effect 且大于 A/A 噪声"},
  "arms": [
    {"name": "before", "desc": "修前", "path": "materials/warm-before.html"},
    {"name": "after",  "desc": "修后", "text": "也可以直接给一段文字，与 path 二选一"}
  ],
  "aa": true,
  "perms": 10000,
  "perm_seed": 1
}
```

- v1 只比**两版**（arms 恰好 2 个）；`aa:true` 会把随机选中的一版再贴一个孪生标签，用来量噪声。
- `name`/`desc` 只给登记的人，揭盲才用；评分材料（`path` 的文件或目录、`text`）会被复制到 `blind/<标签>/`，**材料里不能出现版本名**（assign 会查，查到就拒）。
- `perms`（置换/自助次数，不少于 10000，缺省 10000）与 `perm_seed`（缺省 1）**预注册进公开 spec**；analyze 不接受 `--perms/--seed`，统计者没法私下试几个次数挑出 p<alpha 的。同输入同输出，重跑只会逐字节还原。
- `n_per_arm` 太小（比如 alpha=0.05 时小于 4）注定判不出，register 就拒绝。

## 谁看哪个文件（v2：公开 spec 与分发者文件分开）

register 把你写的完整 spec 拆成两份：

- **公开 spec**（`trials/<id>/spec.json`，被哈希、统计者必读）：假设、主读数、n、判胜规则、aa，以及两版材料的**加盐承诺**（`material_commit`）。**不含**版本名、说明、材料原文、路径。承诺带随机盐，拿 `blind/Xn/` 的内容哈希去比也比不出对应。
- **分发者文件**（`private.sealed`，0400）：版本名、说明、材料、盐。**默认写到 `distributor/<id>/`，在统计者的 `trials/` 目录之外；`--private-file`/`--key-file` 指向 `trials/` 里面会被拒**，`trials/<id>/` 里只有公开 spec、labels.tsv、ledger.log、blind/、scores 与结论，**顶层只许已知文件名**（`spec.json`、`spec.sha256`、`labels.tsv`、`ledger.log`、`conclusion.txt`、`blind/`；`blind/` 里只许 `rater-sheet.tsv` 与各标签目录），多出任何文件（不管叫什么名、什么后缀）analyze 都拒绝；scores 表请放在试验目录外。密封件路径先解符号链接、再不分大小写（macOS 卷不分大小写）判断是否落在 `trials/` 内。assign 要读分发者文件，并核"材料仍与承诺一致"，登记后偷换材料会被拒。
- 同机同一用户时，目录分开只是程序上的隔离，不是权限隔离；真三盲请把 `distributor/` 交给别的人/别的机器。

| 谁 | 看到什么 | 看不到什么 |
|---|---|---|
| 被测者/评分者（单盲、双盲） | `blind/rater-sheet.tsv` 与 `blind/<标签>/`（只给这个目录） | 其余一切 |
| 统计者（三盲）：`analyze` | 公开 spec、`labels.tsv`（标签与角色）、`ledger.log`、`scores.tsv` | `distributor/` 下的 `key.sealed`、`private.sealed`、assign 的种子；analyze 从不打开它们 |
| 分发者/钥匙保管方 | `distributor/<id>/` 下的 `private.sealed`、`key.sealed`（0400，可 `--key-file` 放别处，但不能在 `trials/` 里） | — |

## 防事后改（账与哈希）

`ledger.log` 是只追加的哈希链账：register 记 spec 哈希；assign 记 labels.tsv 哈希与钥匙承诺；analyze **第一次运行就钉死**结论哈希、`perm_seed`、`perms`、分数表哈希，并打印 `ledger_head`；unblind 记揭盲后的最终哈希。

- 改 spec、改 spec.sha256、改 labels.tsv、改账里任何一行：与账或哈希链对不上就拒。
- 改结论文件：unblind 先核结论哈希，对不上就拒；揭盲后再改，`verify` 能发现。
- 挪走结论文件再换种子/次数重算：账里已钉死第一次 analyze，拒绝。
- 对调 labels.tsv 里的角色：unblind 用钥匙里的孪生标记核对，不一致就拒；钥匙里也记着 spec 哈希，spec 被换同样拒。
- **统计者跑完 analyze，要把它打印的 `ledger_head` 交给钥匙保管方；`unblind` 与（analyze 之后的）`verify` 必须带 `--ledger-head`，不带就拒。** 账头是 analyze 那一行的哈希：删掉账的最后一行、整本重写成另一本，账头都对不上。再加 register 打印的 `spec_sha256`（analyze 的 `--spec-sha`）和钥匙保管方手里的 key.sealed（它也记着 spec 哈希与孪生标记）。
- 样本比预注册多也拒（防看完再加）；样本没收齐，明说"不够判"（退出码 3，不写结论，不钉死）。
- 种子与钥匙一起保管：知道种子的人能重算出标签对应（两版只有 2 种排法），统计者不要拿到它。

## scores.tsv

制表符分隔，`label<TAB>score`（可带表头 `label<TAB>score`，多余列忽略，`#` 开头为注释）；每个标签恰好 `n_per_arm` 行。

## analyze 怎么判

置换检验（只用标准库，复用 sim 的固定种子生成器，同种子同输出）：差值、95% 区间（自助法）、双侧 p；次数 `perms` 与置换种子 `perm_seed` 取自预注册的公开 spec（perms 不少于 10000，缺省 10000 与 1），命令行不能改。

1. 样本太少（置换检验最小可能 p 都大于 alpha）→ `INSUFFICIENT` 不够判。
2. 有 A/A：A/B 的差 ≤ A/A 两个孪生的差 → `NO_DIFF_NOISE`：差别小于噪声＝没差别。A/A 自己就显出显著差时另写 `aa_warning`。
3. p ≥ alpha 或差值 < min_effect → `NO_DIFF`。
4. 否则 `WIN`，按 `direction` 报胜出的标签（揭盲后才对应到版本）。

## 退出码

0 成功；1 被拒绝/出错；2 用法错误；3 样本不够判。
