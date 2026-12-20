package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	cosmosBegin  = "<!-- cosmos-status:begin -->"
	cosmosEnd    = "<!-- cosmos-status:end -->"
	cosmosIssue  = "https://github.com/zxx820102-create/xyz-kernel/issues/new?template=verify_cosmos_edge.yml"
	cosmosPortal = "https://zxx820102-create.github.io/xyz-portal/cosmos.html"
	cosmosHome   = "https://uvwxyz.cc.cd/"
	// Backticks cannot sit inside the raw-string templates below.
	cosmosRefresh = "`make cosmos-status`"
)

// reading is the summary without its time, so the README can lead with the time.
func (s cosmosStatus) reading(english bool) string {
	human := "人步数据本版未提供"
	if english {
		human = "Human step counts unavailable"
	}
	if h := s.Human; h != nil {
		title := "人步"
		if english {
			title = "Human steps"
		}
		human = fmt.Sprintf("%s A %d/%d · B %d/%d", title, h.A, h.Total, h.B, h.Total)
	}
	format := "从起点走通 %d/%d 步（%s） · 弱连通分量 %d · %s · 版本 %s"
	if english {
		format = "%d/%d steps reachable (%s) · %d weak components · %s · Version %s"
	}
	return fmt.Sprintf(format, s.Reachable, s.Total, s.Percent, s.Weak, human, s.SHA12)
}

func (s cosmosStatus) stamp() string { return s.AsOf.Format(time.DateTime) + " UTC+8" }

func (s cosmosStatus) summary(english bool) string {
	return s.reading(english) + " · " + s.stamp()
}

func (s cosmosStatus) readme(english bool) string {
	if english {
		return fmt.Sprintf(`## Tracing 13.8 billion years

Reading as of %s (it does not update itself): %s

The percentage only measures connectivity, not how much is understood or proven. Some paths still need review. Maintainers refresh it with %s ([steps](kernel/chain/README.md#cosmos-status)).

[How we count](docs/cosmos-status.md) · [Explore the story](%s) · [Check one sentence](%s) · [XYZ home](%s)`, s.stamp(), s.reading(true), cosmosRefresh, cosmosPortal, cosmosIssue, cosmosHome)
	}
	return fmt.Sprintf(`## 一起恢复 138 亿年

截至 %s 的读数，不会自己更新：%s

这个百分比只表示连通程度，不表示搞懂或证实了多少。走通的路里还有待核的部分。维护者用 %s 刷新（[步骤](kernel/chain/README.md#cosmos-status)）。

[读数怎么算](docs/cosmos-status.md) · [读宇宙卷](%s) · [一起核一句原文](%s) · [XYZ 官网](%s)`, s.stamp(), s.reading(false), cosmosRefresh, cosmosPortal, cosmosIssue, cosmosHome)
}

func (s cosmosStatus) markdown() string {
	return fmt.Sprintf(`# 从大爆炸到今天，走通了多少步？

**%s**

从大爆炸出发，顺着记录能走到哪一步的起点，这一步就算走通。路径里可能有待核的连接。这个百分比只表示连通程度。

- **弱连通分量**指暂时不看方向时，所有记录分成多少个互不相连的部分。
- **人步**指与人有关的步骤，按能否走到这一步的终点来数。A 排除待核连接，B 包含待核连接。两者用同一批人步作分母。

[一起核一句原文](%s) · [怎样参与](../CONTRIBUTING.md) · [读宇宙卷](%s) · [XYZ 官网](%s)

[下载这次的读数](cosmos-status.json) · [计算与刷新方法](../kernel/chain/README.md#cosmos-status)

%s. Paths can include pending links. A excludes them and B includes them.
`, s.summary(false), cosmosIssue, cosmosPortal, cosmosHome, s.summary(true))
}

func (s cosmosStatus) aiText() string {
	return fmt.Sprintf(`从大爆炸到今天，138 亿年是怎样一步步走过来的？

我们在整理宇宙、生命和人的历史，逐句核对一件事怎样引出了下一件事。
%s

走通一步，指从最初出发，顺着已有记录能走到这一步的起点。路上有些连接还在等人核对。百分比只说有多少步连得上。
弱连通分量是暂时不看方向时互不相连的部分数。人步单看与人有关的步骤能否走到终点。A 不走待核连接，B 可以走。

哪一段最难？
人和黑猩猩的祖先分成两支后，最初几百万年的化石很少。哪些早期祖先彼此相连，科学家还在研究。

我能帮什么忙？
在手机上请常用的 AI 找一句维基百科原文，说明一件事怎样引出下一件事。请它附上词条名和带 oldid 的固定链接。打不开原页就请它直说，不要猜。
点开链接，对一对原句。它说的是因果或传承，还是只说归属、先后、并列？方向有没有反？人名、物种名或范围有没有被说得太具体？不确定就写不确定。
没有 GitHub 也能核对，先把链接、原句和判断留在自己手机上。愿意公开分享的读者可用下方 GitHub 表单。维基百科文字按 CC BY-SA 许可使用，请注明出处并附链接。
宇宙卷与可复制的提问 %s
GitHub 表单 %s

Tracing 13.8 billion years from the Big Bang to today
%s
Some paths still need review. A excludes pending links and B includes them. Early fossils after our lineage split from that of chimpanzees are scarce. Check one Wikipedia sentence against its permanent link. Does it give a cause or descent in the right direction, or just a category, sequence or list? Save your judgment on your phone or share it with attribution using the form above.
`, s.summary(false), cosmosPortal, cosmosIssue, s.summary(true))
}

type cosmosFile struct {
	path string
	data []byte
}

// Both languages use A n/m and B n/m. A zero numerator is a real reading.
var cosmosHumanReading = regexp.MustCompile(`\b[AB]\s+\d+/\d+\b`)

func (s cosmosStatus) replaceReadme(path string, english bool) (cosmosFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return cosmosFile{}, err
	}
	text := string(data)
	head, rest, _ := strings.Cut(text, cosmosBegin)
	current, tail, ok := strings.Cut(rest, cosmosEnd)
	if !ok || strings.Count(text, cosmosBegin) != 1 || strings.Count(text, cosmosEnd) != 1 {
		return cosmosFile{}, fmt.Errorf("%s 缺少唯一且有序的状态标记", path)
	}
	if s.Human == nil && cosmosHumanReading.MatchString(current) {
		return cosmosFile{}, fmt.Errorf("%s 已有人步 A/B，未更新读数。请提供同版报告，运行 make cosmos-status HUMAN_REACH=report.json 或 chain status --human-reach report.json", path)
	}
	body := head + cosmosBegin + "\n" + s.readme(english) + "\n" + cosmosEnd + tail
	return cosmosFile{path, []byte(body)}, nil
}

func (s cosmosStatus) writeStatus(portal string) error {
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	files := []cosmosFile{{"docs/cosmos-status.json", raw}, {"docs/cosmos-status.md", []byte(s.markdown())}}
	for _, name := range []string{"README.md", "README.zh-CN.md"} {
		file, err := s.replaceReadme(name, name == "README.md")
		if err != nil {
			return err
		}
		files = append(files, file)
	}
	if portal != "" {
		info, err := os.Lstat(filepath.Join(portal, "cosmos.html"))
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("--portal 需要含 cosmos.html 的本地目录")
		}
		// Plain text on static hosts may have no HTTP charset. Mark UTF-8
		// explicitly so a Chinese browser does not decode these pages as GBK.
		ai := []byte("\uFEFF" + s.aiText())
		files = append(files, cosmosFile{filepath.Join(portal, "cosmos-status.json"), raw},
			cosmosFile{filepath.Join(portal, "ai.txt"), ai}, cosmosFile{filepath.Join(portal, "site-cand", "llms.txt"), ai})
	}
	return writeCosmosFiles(files)
}

// Check both README blocks and every target before replacing any output.
// Rename within each directory so readers never see a partially written JSON.
func writeCosmosFiles(files []cosmosFile) error {
	for _, file := range files {
		if err := checkCosmosTarget(file.path); err != nil {
			return err
		}
	}
	for _, file := range files {
		if err := file.save(); err != nil {
			return err
		}
	}
	return nil
}

func checkCosmosTarget(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("需要普通目录 %s", dir)
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("需要普通文件 %s", path)
	}
	return nil
}

func (f cosmosFile) save() error {
	if old, err := os.ReadFile(f.path); err == nil && bytes.Equal(old, f.data) {
		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(f.path), ".cosmos-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(f.data)
	if err == nil {
		err = tmp.Chmod(0644)
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), f.path)
}
