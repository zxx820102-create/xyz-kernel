# 冻结链的离线查询

从仓库根运行 `make build`。六个命令只读显式指定的 UTF-8 TSV，输出 JSON。frontier 另在当前工作目录新建起点池文件。要求标准 16 列、LF 结行。支持整行引号原文，双引号没有分列作用。

```sh
x=./bin/xyz-hyper
s=kernel/chain/testdata/small.tsv
"$x" chain reach "$s"
"$x" chain gaps "$s" --mode A
"$x" chain path "$s" 丁 --mode B
"$x" chain reach "$s" --manifest > bin/prev.json
"$x" chain check "$s" --prev bin/prev.json
```

`reach` 并报 A、B 和 Legacy。A 排除候选及非作者判空白行后重走。B 在全图走，分列 Regular 和 Pending。ViaPending 是必须经过待核行才能到达的常规步数，已包含在 Regular 里。Legacy 是对拍用旧合数。WishReach 按终点可达统计，ByVerdict 的空字符串表示空判。Cuts 里的 LostOtherSteps 不含屏蔽的那条边。Z0-2 即使缺失也会标注。详情见 [ADR 0005](../../docs/adr/0005-chain-in-kernel.md)。

`dag` 把每条收录的 from→to 当作 138 亿年因果链的一个节点（`CosmicCommonsDAG.AddNode`），父不存在报断；入链且判词非空的行再走 `VerifyNode`（验者身份由行号拼出，所以 `verdict_filled` 只表示「非作者判列非空」，不是独立复核）。输出断点数（breaks）、卡在上游环或断之后未入链的行数（blocked，不是断点）、非作者判为空的收录行数（unverified，不论入链与否，与 `chain check` 口径一致）。入链用「与」语义（所有父先入链），与 `reach` 的「或」口径不同，`placed` 不要拿去和 reach 比。

`gaps` 和 `path` 必须选 A 或 B。路径目标先按节点的规范名、完整 ID 或十六进制前缀匹配。无匹配时再按原始 key 或 seg/key 找终点，歧义报错。目标已知但不可达时返回「不可达」。关系标注跟随算法版本，第一版只认 how 原文「先后」，其余报「未知」。

## 下一步补哪里

```sh
"$x" chain cuts "$s" --mode B --min 20
"$x" chain frontier "$s" --mode B --top 150
"$x" chain frontier "$s" --mode A --strict-time
```

两条命令都必须选 A 或 B。`--min` 和 `--top` 只收正整数，省略时列全部。输出带 `SrcSHA`。年代 `Mya` 按距今百万年计，数越大越早，无法解析的年代为 `null`。

- `cuts` 只列断开后有节点失去根路径的边，含根边和通往叶子的割边。按 `LostSteps` 降序，同分按 (seg,key) 降序。丢步包含断边自身，等于 reach 的 LostOtherSteps 加一。`--min 20` 复现旧脚本门槛。`LostNodes` 是失去的规范名列表。From、To 为原文，Target 为规范名，年代取该边的 mya。
- `frontier` 只选从根不可达、有出边且没有入边的节点，无入口的孤环不列。按 `GainSteps` 降序，同分按规范名升序。`Total` 是截取前的入口数。每个入口独自计算能新增的步数，同一条边在一个入口内只算一次，不同入口之间可能重叠。段和键取按 (seg,key) 升序的第一条出边，年代取首个能解析的出边年代。
- 每个入口的 `Pool` 指向新建的 `chain-pools-*/pool-NNN.tsv`，相对执行目录，`PoolN` 为行数。文件无表头，三列依次为 mya、段、规范名。候选取该模式下从根可达的边的终点，按 (seg,key) 升序扫描，同名保留最后一条的年代与段。按年代从早到晚排列，同年代沿用首次出现顺序，未知写 None 排最后。
- **严格要求起点不晚于入口时加 `--strict-time`**，只收双方年代都已知且起点 mya ≥ 入口 mya 的节点。入口年代未知时严格池为空。默认与 gaps-unreach7.py 对拍，保留未知年代，双方年代已知时下限为 `入口 mya × 0.98 − 0.0001`。池只供找线索，接边仍要查证据。

## 增量对账

`reach --manifest` 为已知上版建立本地对账清单，不执行全表体检。保留可信副本并独立核验它的摘要。清单记录所有行的键和指纹，便于识别新行及旧端点写法。双表和逐键更改依据只覆盖收录行。清单校验和用于识别损坏。首包登记、可信版本发布及正式落地闸另行处理，不把本地清单当作受信胶囊。

`check` 单独运行会把所有行当新增。合成样本故意含环，全表体检应失败。带 `--prev` 时保留旧图，校验列数、重复键、年代单位、时间倒流（新边与同节点上下游已有边相比，下一步比本步早 50% 以上且超过 1 Ma 即挡；mya 读不出数的新边不挡也不算过，只计数报“undated”）、自环、新增环及全半角异写。另对全部旧收录键比较 16 列原文加 LF 的 SHA-256。仅追加无需说明。改为不收按撤回处理，换键按旧键撤回加新键新增处理。

有更改时传 `--changes changes.json`，文件为 JSON 数组。每个对象必须含字符串 `seg`、`key`、`kind`、`old`、`reason`。kind 为「更正」时另填 `new`，为「撤回」时省略 `new`。old 和 new 取相应清单 Leaves 的 SHA。reason 是非空依据，真实性由非作者核查。用 `check --prev bin/prev.json --changes changes.json --manifest > bin/next.json` 输出过检后的新清单。失败退出非零，保留上版文件。

## 验证

`go test ./kernel/chain ./cmd/xyz-hyper -run '^TestChain'` 只用合成数据。合成节点表按 Python `json.dumps(ensure_ascii=False, separators=(',', ':'))` 规则生成，Go 测试逐字节核对。冻结源不入仓。本机运行 `make chain-parity SRC=<冻结副本>`，可用 `REACH_NOW` 指定既有 Python 脚本。两边共用同一份输入字节，逐项比对并核对 frozen.golden 里的全长源摘要，未登记的版本报错。
