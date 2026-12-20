# 数据许可 · Data License

本仓库里有三类东西，许可各不相同。Three kinds of material, three different terms.

| 类别 | 许可 | 适用范围 |
| :--- | :--- | :--- |
| 代码 Code | [Apache-2.0](LICENSE) | 全部源代码、脚本、测试与测试数据（含 `kernel/chain/testdata/` 里的合成样例）、文档，除非下面另有说明 |
| 公共数据 Public data | [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) | 见下方「公共数据清单」 |
| 个人记忆 Personal memory | 不授权 Not licensed | 任何人用 `xyz-memory` 存下的记忆 |

## 公共数据清单（CC BY-SA 4.0）

公共数据指 138 亿年因果链和人类进展图谱：规则是每一条都要附公开出处，任何人可补、可核、可撤回。

本仓库里今天属于这一类的文件：

- `kernel/chain/rel.tsv`、`kernel/chain/how.tsv`、`kernel/chain/spectrum.tsv`（链的关系标注、方式分类和类别表）
- `docs/cosmos-status.json`、`docs/cosmos-status.md`（链的连通读数快照）
- 用 `xyz-hyper chain pack` 从公共链表打出的 `cosmos.xyz` 胶囊

完整的 138 亿年链表和人类进展图谱目前不在本仓库里。它们（或它们的任何部分）以后进入本仓库时，同样按 CC BY-SA 4.0 发布，并在这里补上路径。

为什么是相同方式共享（SA）：链里有逐字引用的维基百科原句，维基百科文字按 CC BY-SA 4.0 授权，含这些原句的数据只能以相同方式共享。

**署名**：「XYZ Contributors」，并附本仓库地址。含维基百科原句的数据，另署「Wikipedia contributors」。现在本仓库的 `kernel/chain/rel.tsv` 里的英文片段摘自英文维基百科，但这张表没有记逐行的页面与版本号；逐行出处记在完整链表里，完整链表进仓库后按行给出页面与版本号（`oldid`/`revid`）。

## 个人记忆：永远属于本人

- 你用 `xyz-memory` 存下的任何东西（笔记、聊天记录、原声、家人的话）都属于你本人。本项目不对它取得任何权利，也不授权任何人使用。
- 个人记忆不进公共数据，也不会因为你参与了公共数据而被公开。公共数据的提交里不放任何人的原话、聊天记录、日记、家人信息或联系方式。
- 你让某个 AI 读到的记忆，会发给那家 AI 的服务方，按对方的规则处理；那一部分不在本项目控制范围内。

## English summary

- **Code** (source, scripts, tests, test fixtures including the synthetic samples in `kernel/chain/testdata/`, docs): Apache-2.0, see [LICENSE](LICENSE).
- **Public data** (the 13.8-billion-year causal chain and the human progress atlas; in this repository today: `kernel/chain/rel.tsv`, `how.tsv`, `spectrum.tsv`, `docs/cosmos-status.json`, `docs/cosmos-status.md`, and `cosmos.xyz` capsules packed from the public chain): CC BY-SA 4.0. ShareAlike because rows quote Wikipedia verbatim. Attribute "XYZ Contributors"; data quoting Wikipedia also credits "Wikipedia contributors". The English snippets in `kernel/chain/rel.tsv` are taken from English Wikipedia, but that table does not record per-row page and revision; per-row sources live in the full chain and will be given row by row when it is added. The full chain and atlas are not in this repository yet; the same license applies when they are added.
- **Personal memory** stored with `xyz-memory` belongs to the person who stored it. This project claims no rights to it and grants no license. Anything you let an AI read is sent to that AI's provider and handled under its terms.
