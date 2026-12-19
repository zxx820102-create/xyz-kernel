package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

const chainUsage = `xyz-hyper chain reach <src.tsv|cosmos.xyz> [--manifest]
xyz-hyper chain pack <src.tsv> --out <cosmos.xyz>
xyz-hyper chain verify <cosmos.xyz>
xyz-hyper chain human-reach <src.tsv|cosmos.xyz> --links <LINKS.tsv>
xyz-hyper chain status [--human-reach report.json] [--portal DIR] [--at RFC3339]
xyz-hyper chain check <src.tsv> [--prev manifest.json [--changes changes.json]] [--manifest]
xyz-hyper chain gaps <src.tsv|cosmos.xyz> --mode A|B [--tasks N]
xyz-hyper chain cuts <src.tsv|cosmos.xyz> --mode A|B [--min N]
xyz-hyper chain frontier <src.tsv|cosmos.xyz> --mode A|B [--top N] [--strict-time]
xyz-hyper chain spectrum <src.tsv|cosmos.xyz> --mode A|B
xyz-hyper chain path <src.tsv|cosmos.xyz> <目标> --mode A|B
xyz-hyper chain dag <src.tsv|cosmos.xyz>
pack 按 ADR 0005 将收录双表（edges.tsv/nodes.tsv）与 manifest.json 打包为可四语言验真的 .xyz v2.0 胶囊。
verify 对 .xyz 胶囊做外层 SHA-256、Merkle 根、清单摘要与双表逐字节重建校验（任一篡改即拒绝）。
cuts 默认列全部割边，丢步含断边。frontier 默认列全部入口，在当前目录新建起点池目录。
起点池沿用脚本年代容差，含未知年代。--strict-time 仅保留年代已知且不晚于入口的起点。
默认输出 JSON。reach 并报 A、B、Legacy。reach --manifest 只生成本地比较基线。
human-reach 按 B 图查人步终点从根是否可达，并列旧 LINKS 沿上条回到 Z0 的读数。
status 从首条冻结基准刷新状态页和两份 README，可同步本地网页副本。
check 不传 --prev 时全表体检，传入时检查增量并逐键对账。
dag 把每条收录的 from→to 建成 138 亿年因果链节点（父不存在即断），报断点数（breaks）、卡在上游环或断之后的行数（blocked）与非作者判为空的行数（unverified，不论入链与否）。入链用「与」语义，和 reach 的「或」口径不同，placed 不能拿去和 reach 比。
gaps --tasks N 改出补链任务单：每条丢失其他步数 ≥N 的割边一张卡。
spectrum 按物质、能量、结构、信息统计 what 列，未分类与批次标签单列。`

func cmdChain(args []string) {
	if err := runChain(args[2:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "chain:", err)
		os.Exit(1)
	}
}

type chainOptions struct {
	op, src, out, prev, changes, mode, target, links string
	manifest, strict                                 bool
	minSteps, top, tasks                             int
}

func (o *chainOptions) value(flag, value string) error {
	switch flag {
	case "--out":
		o.out = value
	case "--links":
		o.links = value
	case "--prev":
		o.prev = value
	case "--changes":
		o.changes = value
	case "--mode":
		o.mode = value
	case "--min", "--top":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 {
			return fmt.Errorf("%s 需要正整数", flag)
		}
		if flag == "--min" {
			o.minSteps = n
		} else {
			o.top = n
		}
	}
	return nil
}

func parseChain(args []string) (chainOptions, error) {
	o := chainOptions{op: args[0]}
	seen := map[string]bool{}
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "--") {
			if seen[arg] {
				return o, fmt.Errorf("重复选项 %s", arg)
			}
			seen[arg] = true
		}
		switch arg {
		case "--manifest":
			o.manifest = true
		case "--strict-time":
			o.strict = true
		case "--tasks":
			i++
			if i >= len(args) {
				return o, errors.New(chainUsage)
			}
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 || n > 1<<20 {
				return o, errors.New(chainUsage)
			}
			o.tasks = n
		case "--out", "--prev", "--changes", "--mode", "--min", "--top", "--links":
			i++
			if i >= len(args) || args[i] == "" || strings.HasPrefix(args[i], "--") {
				return o, errors.New(chainUsage)
			}
			if err := o.value(arg, args[i]); err != nil {
				return o, err
			}
		default:
			if o.op == "path" && o.src != "" && o.target == "" && !strings.HasPrefix(arg, "--") {
				o.target = arg
				continue
			}
			if strings.HasPrefix(arg, "-") || o.src != "" {
				return o, errors.New(chainUsage)
			}
			o.src = arg
		}
	}
	if !o.valid() {
		return o, errors.New(chainUsage)
	}
	return o, nil
}

func (o chainOptions) valid() bool {
	if o.src == "" || (o.op == "human-reach") != (o.links != "") {
		return false
	}
	if (o.op == "pack") != (o.out != "") || (o.out != "" && !strings.HasSuffix(o.out, ".xyz")) {
		return false
	}
	if o.op != "check" && (o.prev != "" || o.changes != "") {
		return false
	}
	if o.op != "cuts" && o.minSteps != 0 || o.op != "frontier" && (o.top != 0 || o.strict) || (o.tasks != 0 && o.op != "gaps") {
		return false
	}
	switch o.op {
	case "reach", "check":
		return o.mode == ""
	case "gaps", "path", "cuts", "frontier", "spectrum":
		return !o.manifest
	case "dag", "human-reach", "pack", "verify":
		return o.mode == "" && !o.manifest
	}
	return false
}

func chainInput(path string) ([]byte, error) {
	if path == "" {
		return nil, nil
	}
	return os.ReadFile(path)
}

func checkTable(t *chain.Table, o chainOptions, enc *json.Encoder) error {
	prev, err := chainInput(o.prev)
	if err != nil {
		return err
	}
	changes, err := chainInput(o.changes)
	if err != nil {
		return err
	}
	m, undated, err := t.CheckDetail(prev, changes)
	if err != nil {
		return err
	}
	if o.manifest {
		return enc.Encode(m)
	}
	return enc.Encode(map[string]any{"check": "ok", "incremental": prev != nil, "changes": len(m.Changes), "SrcSHA": m.SrcSHA, "ProjectionSHA": m.ProjectionSHA, "rows": m.EdgeCount, "undated": undated})
}

func dispatchChainOp(t *chain.Table, o chainOptions, enc *json.Encoder) error {
	switch o.op {
	case "human-reach":
		return runHumanReach(t, o.links, enc)
	case "reach":
		if o.manifest {
			return enc.Encode(t.Manifest())
		}
		return enc.Encode(t.Reach())
	case "cuts":
		x, err := t.Cuts(o.mode, o.minSteps)
		if err != nil {
			return err
		}
		return enc.Encode(x)
	case "frontier":
		f, err := t.Frontier(o.mode, o.top)
		if err != nil {
			return err
		}
		return writeFrontier(enc, f, o.strict, ".")
	case "gaps":
		return dispatchChainGaps(t, o, enc)
	case "spectrum":
		x, err := t.Spectrum(o.mode)
		if err != nil {
			return err
		}
		return enc.Encode(x)
	case "path":
		x, err := t.Path(o.mode, o.target)
		if err != nil {
			return err
		}
		return enc.Encode(x)
	case "check":
		return checkTable(t, o, enc)
	case "dag":
		return runChainDAG(t, enc)
	}
	return errors.New(chainUsage)
}

func runHumanReach(t *chain.Table, path string, enc *json.Encoder) error {
	links, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	report, err := t.HumanReach(links)
	if err != nil {
		return err
	}
	return enc.Encode(report)
}

func dispatchChainGaps(t *chain.Table, o chainOptions, enc *json.Encoder) error {
	if o.tasks != 0 {
		x, err := t.CutTasks(o.mode, o.tasks)
		if err != nil {
			return err
		}
		return enc.Encode(x)
	}
	x, err := t.Gaps(o.mode)
	if err != nil {
		return err
	}
	return enc.Encode(x)
}

func runChain(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(chainUsage)
	}
	if args[0] == "help" || args[0] == "--help" {
		_, err := fmt.Fprintln(out, chainUsage)
		return err
	}
	if args[0] == "status" {
		return runCosmosStatus(args[1:], out)
	}
	o, err := parseChain(args)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	if o.op == "pack" {
		return runChainPack(o.src, o.out, enc)
	}
	if o.op == "verify" {
		return runChainVerify(o.src, enc)
	}
	t, err := loadChainSource(o.src)
	if err != nil {
		return err
	}
	return dispatchChainOp(t, o, enc)
}

type frontierHead struct {
	chain.Head
	Pool  string
	PoolN int
}

type frontierReport struct {
	chain.Query
	Total      int
	StrictTime bool
	Heads      []frontierHead
}

func writeFrontier(enc *json.Encoder, f chain.Frontier, strict bool, base string) error {
	report := frontierReport{f.Query, f.Total, strict, []frontierHead{}}
	if len(f.Heads) == 0 {
		return enc.Encode(report)
	}
	dir, err := os.MkdirTemp(base, "chain-pools-")
	if err != nil {
		return err
	}
	for i, h := range f.Heads {
		path := filepath.Join(dir, fmt.Sprintf("pool-%03d.tsv", i+1))
		data, n := f.Pool(h, strict)
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		core.SecurePrivateFile(path)
		_, writeErr := file.Write(data)
		if err := errors.Join(writeErr, file.Close()); err != nil {
			return err
		}
		report.Heads = append(report.Heads, frontierHead{h, path, n})
	}
	return enc.Encode(report)
}
