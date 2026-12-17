package main

import (
	"fmt"
	"strings"
)

const (
	refRole = "docs/CONTRIBUTE-BY-ROLE.md 第 1 行（任何人，0 代码）"
	refH1   = "TASKS.json H1 + docs/CONTRIBUTE-BY-ROLE.md 第 1 行"
)

const (
	allowNoCode = "只许用：终端命令的输出、docs/ 与 README 文档、浏览器里的暖心页（./bin/xyz-hyper app）；不许读 kernel/、cmd/ 下的源码"
	allowCoder  = "可读源码与 TASKS.json；只在自己的 worktree 里改（make worktree TASK=<id>），不推送、不改主目录"
)

// buildGoal picks one real, doable goal for the person and the document it comes from.
// People who cannot read source only ever get goals that need no source reading.
func buildGoal(p *simPerson, tasks []TaskItem, rng *simRNG) (string, string) {
	p.Allowed = allowNoCode
	if p.CanReadSource {
		p.Allowed = allowCoder
	}
	if p.Role == roleChild || p.Role == roleParent {
		p.Companion = "家长或其他成年人在身边，由成年人操作设备"
	}
	addNotes(p)
	if g, ref, ok := accessGoal(p); ok {
		return g, ref
	}
	switch p.Role {
	case roleNewcoder:
		return coderGoal(tasks, rng, true)
	case roleMaintainer:
		return coderGoal(tasks, rng, false)
	case roleSaboteur:
		return saboteurGoal(rng)
	case roleTranslator:
		return fmt.Sprintf("把暖心页上的一句界面文字翻成%s，写成 3 行 issue 草稿", translateTarget(p.MotherTongue)), refH1
	}
	g := roleGoals[p.Role]
	return g[rng.intn(len(g))], refRole
}

// roleGoals are the goals for people who only use the app and the docs.
var roleGoals = map[string][]string{
	roleVisitor: {
		"第一次来：打开暖心页（./bin/xyz-hyper app，可由会安装的朋友帮忙起），随便点一圈，记下第一个看不懂或点不动的地方",
		"只看 README.md 前三屏，用一句话说出这个项目是做什么的，记下第一个读不懂的词",
	},
	roleComfort: {
		"想求一点安慰：在暖心页写一个小愿，记下哪一步让人觉得被催或被评判",
		"在暖心页读一圈别人的愿，记下哪一处读起来冷、哪一处读起来暖",
	},
	roleParent: {
		"先自己用暖心页走一圈，记下哪些词、哪些图不适合直接给孩子看",
		"手机上打开暖心页给家里老人看，记字大小和按钮好不好按",
	},
	roleChild: {
		"和家长一起打开暖心页：家长操作，孩子看，记孩子指着哪里问了“这是什么”",
		"家长陪着，孩子看暖心页上一个愿，记孩子读不懂的第一个字或图",
	},
	rolePatient: {
		"为在家休养的家人在手机上打开暖心页，读一句话给他听，记字大小和按钮好不好按",
		"打开暖心页，记下哪一处需要连续看很久或不停点，让身体吃力的人会放弃",
	},
	roleDoctor: {
		"午休五分钟：打开暖心页，记下哪句话可能被误读成医疗建议；只记界面措辞，不对任何健康效果下判断",
		"打开暖心页，记下哪一处需要长时间站着或腾出双手才能操作；只记操作负担",
	},
	roleTeacher: {
		"想在课上演示：不装别的软件，3 分钟内能不能把暖心页打开给全班看，记卡在哪一步",
		"按 README.md 的说明，记下哪一句老师读了还是不知道下一步做什么",
	},
	roleDesigner: {
		"在手机和电脑上各看暖心页一次，记 3 处对比度、间距或点击区域的问题，每处写一句怎么改",
	},
}

// coderGoal picks an open task from TASKS.json (tiny/starter for new people, builder or
// above for maintainers) and turns it into a step list.
func coderGoal(tasks []TaskItem, rng *simRNG, newcomer bool) (string, string) {
	var pool []TaskItem
	for _, t := range tasks {
		easy := t.Level == "tiny" || t.Track == "starter"
		if easy == newcomer && t.Level != "human" {
			pool = append(pool, t)
		}
	}
	if len(pool) == 0 {
		return "运行 ./bin/xyz-hyper next，记下没有开放任务时它给出的提示是否说清了下一步", "TASKS.json（当前没有符合的开放任务）"
	}
	t := pool[rng.intn(len(pool))]
	if newcomer {
		return fmt.Sprintf("领任务 %s：%s。步骤：make worktree TASK=%s，改动后运行 %s", t.ID, t.Title, t.ID, t.VerifyCmd), "TASKS.json#" + t.ID
	}
	return fmt.Sprintf("非作者核任务 %s：make worktree TASK=%s 后在干净环境运行 %s，只记它跑通与否，不改代码", t.ID, t.ID, t.VerifyCmd), "TASKS.json#" + t.ID
}

// saboteurGoals only use fake data, inside the saboteur's own worktree.
var saboteurGoals = []string{
	"在自己的 worktree 里往一份 .md 文档塞一行假的私钥样式字符串（用假数据，不碰真密钥），运行 make gate，看能不能被拦住、提示说没说清",
	"随手乱敲命令（如 ./bin/xyz-hyper anything，再试空参数和超长参数），看会不会弄坏任何文件、报错是否友好",
	"在自己的 worktree 里把 TASKS.json 改成不合法的 JSON，运行 make gate，看提示是否指向问题所在，再改回来",
}

func saboteurGoal(rng *simRNG) (string, string) {
	return saboteurGoals[rng.intn(len(saboteurGoals))], "docs/CONTRIBUTE-BY-ROLE.md 第 2 节（Safety floor）"
}

// accessGoal turns a literacy or body difference into an accessibility check, for the
// roles who simply use the app. Professionals keep their role goal (the difference
// shows up in Notes instead).
func accessGoal(p *simPerson) (string, string, bool) {
	switch p.Role {
	case roleVisitor, roleComfort, roleParent, rolePatient, roleChild:
	default:
		return "", "", false
	}
	if p.Literacy == simLitNone {
		return "不识字：只靠图标和身边人念，打开暖心页，记下哪一步必须认字才能继续", refRole, true
	}
	if g, ok := bodyGoals[p.Body]; ok {
		return g, refRole, true
	}
	return "", "", false
}

var bodyGoals = map[string]string{
	"盲或重度低视力（用读屏）":     "用读屏软件走一遍暖心页，记下第一个读不出来或读错的按钮或图",
	"色弱（红绿难分）":         "打开暖心页，记下哪些提示只靠红绿区分、分不清",
	"阅读困难（读字吃力）":       "打开暖心页，记下哪一句话读着吃力、哪一块字太密",
	"听障（需要字幕）":         "打开暖心页，记下哪一处信息只靠声音提示、没有文字替代",
	"手抖或精细动作受限（点小按钮难）": "在手机上打开暖心页，记下哪个按钮太小或离得太近、容易点错",
	"记忆与注意力衰退（长辈常见）":   "走完一个许愿流程，中途停下十分钟再回来，记能不能知道进行到哪一步",
}

func addNotes(p *simPerson) {
	if p.Body != simBodyNone {
		p.Notes = append(p.Notes, "使用条件："+p.Body)
	}
	switch p.Device {
	case simDevOff:
		p.Notes = append(p.Notes, "没有联网：每一步都不许依赖外网，哪一步需要外网就记下")
	case simDevPhone:
		p.Notes = append(p.Notes, "网络断续：每一步记下等了多久、断了几次")
	}
	if !strings.HasPrefix(p.MotherTongue, "中文") {
		p.Notes = append(p.Notes, "界面只有中文：记下看不懂的次数")
	}
}

// translateTarget names the language a translator would translate into.
func translateTarget(tongue string) string {
	if strings.HasPrefix(tongue, "中文") {
		return "英语"
	}
	if strings.HasPrefix(tongue, "其他语言·") {
		return "自己地区的本地语言（" + strings.TrimPrefix(tongue, "其他语言·") + "）"
	}
	return tongue
}
