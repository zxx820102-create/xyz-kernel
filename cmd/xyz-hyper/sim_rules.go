package main

// Category names that the rules below refer to; they must match sim/population.tsv.
const (
	simAge014    = "0-14岁"
	simAge1517   = "15-17岁"
	simAge1824   = "18-24岁"
	simAge2564   = "25-64岁"
	simAge65     = "65岁及以上"
	simLitMinor  = "未成年·识字在发展中（家长陪读）"
	simLitFluent = "成年·能流利读写"
	simLitNone   = "成年·基本不识字"
	simDevOff    = "没有联网（离线）"
	simDevPhone  = "仅旧手机·断续 2G/3G/4G"
	simDevShared = "手机为主·偶用共享电脑"
	simDevPC     = "自有电脑·稳定宽带"
	simBodyNone  = "无明显差异"
)

const (
	roleVisitor    = "路过的访客"
	roleComfort    = "想求一点安慰的人"
	roleParent     = "家长"
	roleChild      = "孩子（家长陪同）"
	rolePatient    = "病人或家属"
	roleDoctor     = "医生或护士"
	roleTeacher    = "老师"
	roleTranslator = "翻译"
	roleDesigner   = "设计师"
	roleNewcoder   = "写代码的新人"
	roleMaintainer = "维护者"
	roleSaboteur   = "故意搞破坏的人"
)

// simRule limits what a role can be (nil = anything) and whether they may read source.
type simRule struct {
	Ages       []string
	Devices    []string
	NeedFluent bool
	CanCode    bool
}

var (
	adultAges  = []string{simAge1824, simAge2564, simAge65}
	workerAges = []string{simAge1824, simAge2564}
	anyDevice  = []string{simDevOff, simDevPhone, simDevShared, simDevPC}
	onlineDev  = []string{simDevPhone, simDevShared, simDevPC}
	computers  = []string{simDevShared, simDevPC}
)

// simRules is the one place that says who can be what. Minors (under 18) exist only as
// the child role, always with an adult beside them.
var simRules = map[string]simRule{
	roleVisitor:    {Ages: adultAges, Devices: anyDevice},
	roleComfort:    {Ages: adultAges, Devices: anyDevice},
	roleParent:     {Ages: adultAges, Devices: anyDevice},
	roleChild:      {Ages: []string{simAge014, simAge1517}, Devices: anyDevice},
	rolePatient:    {Ages: adultAges, Devices: anyDevice},
	roleDoctor:     {Ages: []string{simAge2564}, Devices: onlineDev, NeedFluent: true},
	roleTeacher:    {Ages: []string{simAge2564}, Devices: onlineDev, NeedFluent: true},
	roleTranslator: {Ages: adultAges, Devices: onlineDev, NeedFluent: true},
	roleDesigner:   {Ages: workerAges, Devices: computers, NeedFluent: true},
	roleNewcoder:   {Ages: workerAges, Devices: computers, NeedFluent: true, CanCode: true},
	roleMaintainer: {Ages: []string{simAge2564}, Devices: []string{simDevPC}, NeedFluent: true, CanCode: true},
	roleSaboteur:   {Ages: workerAges, Devices: computers, NeedFluent: true, CanCode: true},
}
