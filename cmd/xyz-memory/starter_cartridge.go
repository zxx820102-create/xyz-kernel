package main

import (
	"encoding/json"
	"net/http"
)

const builtinStarterCartridgeTSV = `seg	key	from	to	what	how	mya	scale	page	revid	grade	机械核	非作者判	判词理由	收否	原句
Z0	Z0-1	第一性原理与物理约束	可证伪假设	推导	从守恒律与边界条件提出可检验预测	0	科学方法	Starter	1	原句直说	核		入门示范	收	"所有可靠知识始于可检验的约束条件"
Z0	ST-02	可证伪假设	独立复现与对照实验	验证	由非作者团队在隔离条件下独立检验预测	0	科学方法	Starter	1	原句直说	核		入门示范	收	"独立复现是区分真知与巧合的分水岭"
Z0	ST-03	独立复现与对照实验	负知识避坑胶囊	沉淀	将证伪路径与失败条件结构化归档防止重复试错	0	负知识库	Starter	1	原句直说	核		入门示范	收	"记录失败原因比隐瞒失败更能加速文明进步"
Z0	ST-04	独立复现与对照实验	可验真因果卡带	封装	以域分离哈希根与Ed25519签名封存可验证因果链	0	XYZ协议	Starter	1	原句直说	核		入门示范	收	"知识封装为离线可验真文件永不依赖单一平台"
Z0	ST-05	负知识避坑胶囊	可验真因果卡带	校正	以反例门禁持续收紧公共知识图谱的可靠性边界	0	XYZ协议	Starter	1	原句直说	核		入门示范	收	"负知识与正知识双螺旋共振提升决策下限"
Z0	ST-06	可验真因果卡带	本机主权AI协同	赋能	通过MCP与只读卡带让任意AI调用公开真知	0	双舟架构	Starter	1	原句直说	核		入门示范	收	"私人记忆留在本机公共真知全球离线共享"
`

func handleStudioStarterCartridge(dir, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeStudioSecurityHeaders(w)
		if r.Method != http.MethodPost || !studioAuthed(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if !studioSameOrigin(w, r) {
			return
		}
		capBytes, err := forgeCausalCartridge(builtinStarterCartridgeTSV)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		summary, err := installVerifiedCartridge(dir, "starter-science", capBytes)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(summary)
	}
}
