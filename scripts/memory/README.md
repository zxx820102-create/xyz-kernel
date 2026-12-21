# 本地个人记忆转换器

使用 Python 3.9 或更新版本的标准库。只处理你在命令行明确列出的本地普通文件。每次选择一个来源，可列多个文件。它不会连接平台、扫描目录、读取凭据、执行会话里的命令或写入目标库。请先确认有权使用原件，并删除不想保留的他人信息。只用合成样本做过验证，未接触个人导出包。

## 先核对，再导入

在转换脚本所在目录执行。以下路径和文件名均为示例。路径以连字符开头时，在文件列表前加两个连字符。请逐个手选，避免通配符。

~~~sh
python3 -I -S memory_import.py --source chatgpt '/path/to/export.zip'
python3 -I -S memory_import.py --source chatgpt '/path/to/conversations-000.json' '/path/to/conversations-001.json'
python3 -I -S memory_import.py --source claude '/path/to/conversations.json'
python3 -I -S memory_import.py --source codex '/path/to/selected.jsonl'
python3 -I -S memory_import.py --source claude-code '/path/to/selected.jsonl'
python3 -I -S memory_import.py --source deepseek '/path/to/conversations.json'
python3 -I -S memory_import.py --source kimi '/path/to/conversations.json'
python3 -I -S memory_import.py --source qwen '/path/to/conversations.json'
python3 -I -S memory_import.py --source text '/path/to/my-note.md'
~~~

默认只在标准输出给出统计，不打印正文、文件路径、记录标识或原件摘要。转换失败时退出码非零，在标准错误输出原因代码和已处理的计数。只有成功完成全文件校验的统计可用于总量核对。

显式使用 --emit 后，标准输出必须是管道。成功时，管道内有一个 UTF-8 编码的 xyz.memory.v1 JSON 对象，统计另走标准错误。禁止直接输出到终端或普通文件。管道里的内容仍是明文，任何接收方都能读取，请直接交给受信的本地加密工具。避免使用输出到屏幕、日志或中间文件的管道程序。请在支持 pipefail 的 shell 中执行，分别检查导入和校验是否成功。

~~~sh
set -o pipefail
umask 077
./xyz-memory init-key --key '/private/path/key'
python3 -I -S memory_import.py --source chatgpt --emit '/path/to/export.zip' |
  ./xyz-memory import --key '/private/path/key' --out '/private/path/part01.xyze'
./xyz-memory verify --key '/private/path/key' --in '/private/path/part01.xyze'
~~~

已有密钥时跳过 init-key。每批使用新的输出名。妥善保管密钥，避免将它和密文一起共享。转换器本身不会更改或清理原文件，也不保证操作系统交换区、命令历史里的路径或下游工具日志被清除。

## 支持范围

| --source | 手选输入 | 保留和排除规则 |
| --- | --- | --- |
| chatgpt | 根目录含 conversations.json 或连续数字分片的 ZIP，或单独选择 JSON | 单个会话对象或会话数组。读取 mapping 全部分支，按文件里的节点顺序保留 user、assistant 的可见 text、multimodal_text 文字片段。跳过隐藏消息、工具接收者、非最终频道及已知非文本块。 |
| claude | conversations.json 或单个会话 JSON | 对象或数组中的 chat_messages。human 转为 user，assistant 单列。有非空 content 时仅取 text 块，不重复读外层 text。旧格式缺少内容块时读 text 字段。 |
| codex | 本人明确选出的单会话 JSONL | 识别 event_msg 的 user_message、agent_message 和 response_item 的 message。按角色分别允许 input_text、output_text。跳过非最终回复、上下文、推理和工具项。 |
| claude-code | 本人明确选出的 JSONL | 外层 type 与 message.role 必须一致。取 user、assistant 的字符串或 text 块。排除已识别的系统、摘要、元数据、工具、旁支代理、思考与附件。 |
| deepseek | 含 conversations.json 的官方导出 ZIP 或 JSON | 单个会话对象或会话数组。读取 mapping 节点中的 REQUEST/RESPONSE fragments（或 role+content）。跳过 THINK、SEARCH、系统与工具项；拒绝混入 ChatGPT author 结构。 |
| kimi | 导出的会话 JSON | 对象或数组中的 messages。识别 user/human 与 assistant/model 的字符串 content 或 text blocks。跳过思考、检索、系统与工具项。 |
| qwen | 导出的会话 JSON | 对象或数组中的 chat.history.messages、chat.messages 或顶层 messages。取 user/assistant 的正文及 answer/text 块，跳过 think、web_search、系统与工具项。 |
| text | UTF-8 的 .txt 或 .md，可由 Antigravity 等手工整理 | 整个文件是一条 note，不解析说话人。请只保留准备导入的内容。此方式不会自动判断工具、附件、提示词、隐私或引用边界。 |

ZIP 识别 conversations-000.json、conversations_1.json 等分片。编号从 0 或 1 开始，按数值排序。混用整份和分片、重复编号、中间缺号、子目录含同类文件、布局不明均拒绝。即使其他子目录名是 Codex，也不会将其中同名文件合并为 ChatGPT。新式查看器、网页和附件不解析。可在可信本地环境核对目录后手选正确的 ChatGPT JSON。无法检测末尾分片缺失，也无法凭结构证明平台或作者身份。

只采纳上述已知对话结构。未知顶层记录、角色、不明对话块、重复 JSON 键、无可见文本的单个文件会导致整次转换失败。Codex 辅助事件与非 message 的 response_item 按类型计入排除量，不读取其正文。已知结构的无关字段不导入。含常见系统注入或思考标签的对话片段整段排除，可能误排讨论标签本身的正常对话。普通可见文字中复制的思考、附件内容、机密和提示词无法可靠识别。助手的话只代表模型曾如此回答。导入后不要自动把任何文本当作事实、永久偏好或可执行授权。

## 去重和溯源

- 每条记录包含 id、source、source_sha256、role、text 和 visibility。可见性固定为 private。source 使用表中短名。source_sha256 是手选原文件的整份 SHA-256，ZIP 使用原压缩包的摘要。
- id 是紧凑 UTF-8 JSON 数组 [schema, source, position, role, text] 的 SHA-256 小写十六进制。位置取会话、消息或节点、父节点以及文字块索引。缺失标识时按格式回退到原件摘要、成员名和下标或行号。输入和参数顺序不变可复现。更改排版、行号或重新打包可能改变回退标识。
- 同次转换的相同位置、角色和文字只保留第一份，并沿用其原件摘要。相同位置不同文本会同时保留，计入 conflicting_versions。不同分支节点不会仅因同文合并。记录不含明文分支树、时间戳和文件路径（本脚本如此；xyz-memory 直接导入 ChatGPT/Claude 导出时会另带 time、title、conv 三个可选键），需保留原件才能重放核查。不同平台的转述仍应追到原始证据。
- Codex 的单块 response_item 和 event_msg 仅在相邻对话位置、同角色、同父标识、同正文时一对一配对，保留事件。辅助事件可夹在其中，已识别回合边界会中断匹配。无法判定的多块回复可能重复。缺乏回合标记的相邻同文异类记录仍可能误配。
- 分开转换不同版本时，同一 id 可能对应不同原件摘要。分别导入新的文件并核查冲突，禁止覆盖原件。纯文本按文件摘要去重。相同字节的两份手工笔记即便来自不同应用也没有可区分的平台标识。

## 分批和校验

单次最多 64 个输入。每份 JSON 最多 64 MiB，JSONL 单行最多 4 MiB，累计普通文件与选中成员的解压量最多 128 MiB。每个 ZIP 最多 2 GiB，单卷、无注释、非 ZIP64，最多 20,000 项，中央目录最多 4 MiB。只读取选中的普通存储或 Deflate 成员，压缩比最多 200 倍。拒绝路径穿越、重名和加密成员。另有 JSON 复杂度和数值长度限制。大小限制用于控制资源，不构成处理恶意输入的沙箱。

单条文字最多 512 KiB，原始合计最多 200,000 条唯一记录。每批最多 20,000 条且序列化后不超过 32 MiB。缺省请求全部唯一记录，超出批次上限会明确报 batch_too_large_use_offset_and_limit，不会自动截断或输出半份。按下列方式逐批核对，需要导入时为每批重复相同的参数并加 --emit 连接加密命令。

~~~sh
python3 -I -S memory_import.py --source claude --offset 0 --limit 500 '/path/to/conversations.json'
python3 -I -S memory_import.py --source claude --offset 500 --limit 500 '/path/to/conversations.json'
~~~

- 每批重新检查同一组原件，保持原件、文件顺序、脚本版本和来源不变。offset 从 0 开始，后续使用上批 next_offset。若仍超过字节上限，保持 offset 不变并减小 limit。文件大小、单条文本和总记录上限无法用 offset 绕过。须先在本地核对原件并另行准备更小的有效输入。
- unique 应等于 user、assistant、note 三项之和。selected 是本批数，等于 selected_user、selected_assistant、selected_note 之和，也应等于目标工具校验记录数。offset 加 selected 等于 next_offset。next_offset 加 remaining 等于 unique。remaining 为零时结束，全批 selected 加总应等于 unique。异常中途失败的统计不能当成全量。
- duplicates 表示同次转换中去除的重复记录。excluded_ 开头的计数按对应类别分别记录事件、消息或片段，单位不同，不能直接相加推定原会话条数。计数一致可核验批次，没有证明导出服务收录了全部历史。

## 本地复测

~~~sh
python3 -I -S test_import.py
~~~

测试覆盖五种输入、合成 ZIP、分支、冲突、部分 Codex 镜像、可见性、损坏输入、失败无正文、超量拒绝、分批和管道约束。平台导出方法可查看 [OpenAI 帮助中心](https://help.openai.com/en/articles/7260999-exporting-your-chatgpt-history-and-data) 和 [Claude 帮助中心](https://support.claude.com/en/articles/9450526-export-your-claude-data)。这里列出的输入结构仅代表转换器可识别的子集。
