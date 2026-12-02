// ops_face_healthcomps.go —— 采集组件节拍判据定义件（ops_face.go 行数
// 棘轮拆分件，工单#56157——compBeat/healthComps 判据数据表面=独立内聚
// 单元，与 RPC face 实现段分件；判据语义零动纯迁移）。
package main

import "time"

// compBeat 组件节拍判据：黄/红阈（秒级面 30s/2min 沿 venues.go 同律；事件型
// 面按其拍节钦定——mt5_swap=4h 拍、earn 现率时级、dcd 枚举低频）。host=机位
// （dev 采集机/sg 生产机）；fix=黄/红时的处理建议（runbook 指针，规则化
// 诊断非臆测）。root=同根面簇键兼簇升件 scope（O-46378 修三——同连接
// 同死域面同死并一升件防 flap 簇逐件浪费唤知拍；空=独立面不簇）。
type compBeat struct {
	name, fact, query string
	host              string
	exch, cat         string // 交易所/域分组 + 卡面归类（collect/trade——业主④）
	warn, dead        time.Duration
	zeroState         int32         // 零行态（语义空态组件=0 绿非红）
	zeroNote          string        // 零行旁注（空行≠死的面在此显形）
	fix               string        // 黄/红处理建议
	root              string        // 同根面簇键（簇判据=同连接同死域；空=不簇）
	deployGrace       time.Duration // 部署重建窗豁免（O-46745：DEPLOY rc=0 后窗内死判本拍让位；0=无豁免）
	// 空仓语义合成（工单#56157——push-on-change 流空仓=设计静默非死）：
	// flatQuery 出 bool——true=全 venue 末帧 open=0（空仓期）；陈行死判遇
	// 空仓态改看 flatDeadQuery 活性谕面鲜度（同本面 dead 阈）——持仓期/
	// 读败=原判不动（fail-closed 不豁免）。空集=非空仓（保守向）。
	flatQuery     string
	flatDeadQuery string
}

// mt5CfdTicksQuery MT5 cfd 户桥行情鲜度查询单源（O-47405 真域键口径——
// MT5 桥行情面与利润流空仓活性谕面双消费，工单#56157 抽常量防漂移）。
const mt5CfdTicksQuery = `SELECT max(ts) FROM md_ticks WHERE venue IN
	(SELECT venue FROM fin_venue_roster
	 WHERE proto='cfd' AND state NOT IN ('disabled','removed'))`

// healthComps 采集组件全集（13 件——足迹表+channel 谓词逐件钉死；增组件=增行）。
func healthComps() []compBeat {
	return []compBeat{
		{name: "okxws WS 行情", host: "oci", exch: "OKX", cat: "collect", fact: "md_mark_index mark-price|index-tickers", warn: 30 * time.Second, dead: 2 * time.Minute,
			fix:   "查 OCI 盒: systemctl --user status o-collecto；恢复后镜像自愈回绿",
			query: `SELECT max(recv_ts) FROM md_mark_index WHERE channel IN ('mark-price','index-tickers')`,
			root:  "OKX公共WS簇"},
		// T-0171 快照价格全面退役：spotpoll REST 两健康面（spot_last/mark_price）
		// 随写径同撤——mark/index 行唯一来源=WS（桥全量+活跃集 tickers）。
		{name: "funding WS", host: "oci", exch: "OKX", cat: "collect", fact: "md_funding", warn: 30 * time.Minute, dead: 2 * time.Hour,
			fix:   "查 OCI o-collecto funding 订阅段；结算窗 8h 内静默可容忍",
			query: `SELECT max(recv_ts) FROM md_funding`,
			root:  "OKX公共WS簇"}, // O-46378：同 o-collecto 公共 WS 单连接——连接死全簇同死
		{name: "买五档 depth5", host: "oci", exch: "OKX", cat: "collect", fact: "md_signal kind=depth5", warn: 30 * time.Second, dead: 2 * time.Minute,
			fix:   "查 OCI o-collecto books5 订阅段——断连重订阅会自愈",
			query: `SELECT max(ts) FROM md_signal WHERE kind='depth5'`,
			root:  "OKX公共WS簇"},
		{name: "蒸馏 basis_ann", host: "oci", exch: "蒸馏", cat: "collect", fact: "md_signal kind=basis_ann", warn: 10 * time.Minute, dead: 30 * time.Minute,
			fix:       "查 OCI o-collecto sigdist 日志 basisAnn 段",
			query:     `SELECT max(ts) FROM md_signal WHERE kind='basis_ann'`,
			zeroState: 0, zeroNote: "零行——数据缺（已知缺席 T-0164 立案，非采集死——节拍内正例显正常态）"},
		{name: "蒸馏 funding_view", host: "oci", exch: "蒸馏", cat: "collect", fact: "md_signal kind=funding_view", warn: 10 * time.Minute, dead: 30 * time.Minute,
			fix: "查 OCI o-collecto sigdist 日志；上游 funding 断则随愈",
			query: `SELECT CASE WHEN count(*) FILTER (WHERE (meta->>'next_funding_ts')::timestamptz > now()) > 0
				THEN now() ELSE now()-interval '1 hour' END
				FROM md_signal WHERE kind='funding_view'`}, // T-0199 二巡：稀疏源 ts 恒陈非病——改当值期存活判
		{name: "蒸馏 xvenue_spread", host: "oci", exch: "蒸馏", cat: "collect", fact: "md_signal kind=xvenue_spread", warn: 10 * time.Minute, dead: 30 * time.Minute,
			fix:   "查 OCI o-collecto sigdist+MT5 桥腿（单边陈=该对缺席如实）",
			query: `SELECT max(ts) FROM md_signal WHERE kind='xvenue_spread'`},
		{name: "蒸馏 carry_diff", host: "oci", exch: "蒸馏", cat: "collect", fact: "md_signal kind=carry_diff", warn: 5 * time.Hour, dead: 9 * time.Hour,
			fix:       "随 mt5_swap 4h 拍；超 9h 查 OCI sigdist+MT5 SymbolParams 拉取",
			query:     `SELECT max(ts) FROM md_signal WHERE kind='carry_diff'`,
			zeroState: 0, zeroNote: "随 mt5_swap 4h 拍刷新——拍间陈为设计语义"},
		{name: "蒸馏 mt5_swap", host: "oci", exch: "蒸馏", cat: "collect", fact: "md_signal kind=mt5_swap", warn: 5 * time.Hour, dead: 9 * time.Hour,
			fix:       "4h 慢拍设计；超 9h 查 OCI MT5 桥 swapLoop（凭据/gateway）",
			query:     `SELECT max(ts) FROM md_signal WHERE kind='mt5_swap'`,
			zeroState: 0, zeroNote: "4h 慢拍设计（SymbolParams 日级变量）"},
		{name: "MT5 桥行情", host: "oci", exch: "MT5", cat: "collect", fact: "md_ticks venue∈roster cfd户", warn: 30 * time.Second, dead: 2 * time.Minute,
			fix: "查 OCI 桥共享会话复挂（mt5.session_token 行/SG 汇市巡 owner 活性）与 MT5 gateway 连通",
			// O-47405：venue='mt5' 死键——fin_0257 后 md_ticks 真域=
			// 桥户 token（exness/xmglobal…），真域枚举=fin_venue_roster
			// proto='cfd' 活跃行（同 mt5RosterAccounts NOT IN disabled/
			// removed 口径；新 MT5 经纪商插行自动入面零码改）。
			query: mt5CfdTicksQuery,
			// O-46745：o-core 部署 recreate→桥会话重连~4min 超 dead 阈 2m0s，
			// 每部署必升一件瞬态自复（同形6发全销实证）——DEPLOY rc=0 后
			// 10min 重连上限窗内死判本拍让位，窗外真断照升。
			deployGrace: 10 * time.Minute},
		{name: "MT5 利润流", host: "sg", exch: "MT5", cat: "trade", fact: "md_account_events order_profit", warn: 5 * time.Minute, dead: 30 * time.Minute,
			fix:   "查 SG o-core mt5 会话（OnOrderProfit 推送流）",
			query: `SELECT max(ts) FROM md_account_events WHERE channel='order_profit'`,
			// 工单#56157：空仓静默=canon（mtapi OnOrderProfit push-on-change，
			// open=0 期 profit/eq/bal 恒值零帧=行陈非死——实证升件#56138 假火
			// 正贴 GOLD probe 平仓点）。帧内 data.open 载仓数=仓态真源（采集侧
			// profitSnap 同帧件）：全 venue 末帧 open=0=空仓期，死判改看
			// MT5 桥行情活性谕面（行情死=桥/venue 真死由桥行情面自升，
			// 本面同阈 30min 兜底不双报瞬态）；持仓期流真死照升不误吞。
			// 工单#58205②boot 帧对账补件：平仓 push 丢失/竞态时末帧永停
			// open=1 假态（xmglobal@11:39 open=1 vs boot@17:17 eq=avail 实平
			// 实证）——boot 帧（重连快照 eq/avail 直给）晚于末帧且 eq=avail
			// （保证金占用=0=无仓严格充要，微差容 0.01）=该 venue 实平，
			// 时序锚防 boot 后新仓误吞（新仓 push 必刷新末帧超 boot ts）。
			flatQuery: `WITH pf AS (
				SELECT DISTINCT ON (venue) venue, ts, COALESCE((data->>'open')::numeric,0) AS open
				FROM md_account_events WHERE channel='order_profit' ORDER BY venue, ts DESC
			), bt AS (
				SELECT venue, ts, COALESCE((data->>'eq')::numeric,-1) AS eq,
					COALESCE((data->>'avail')::numeric,-2) AS avail
				FROM md_account_events WHERE channel LIKE '%\_boot' ESCAPE '\'
			)
			SELECT COALESCE(bool_and(COALESCE(
				pf.open = 0
				OR (bt.ts > pf.ts AND bt.eq >= 0 AND abs(bt.eq - bt.avail) < 0.01)
			,false)),false) FROM pf LEFT JOIN bt ON bt.venue = pf.venue`,
			flatDeadQuery: mt5CfdTicksQuery,
			zeroState:     0, zeroNote: "空仓语义——无 MT5 持仓即无利润流（活性判据=MT5 行情行+汇市巡）"},
		{name: "OKX 私有 WS", host: "sg", exch: "OKX", cat: "trade", fact: "md_account_events account|balance_and_position", warn: 30 * time.Second, dead: 2 * time.Minute,
			fix:   "查 SG o-core 私流守日志（凭据/OKX WS 断连）",
			query: `SELECT max(ts) FROM md_account_events WHERE channel IN ('account','balance_and_position')`},
		{name: "earn 现率采样", host: "sg", exch: "OKX", cat: "collect", fact: "md_earn_rate", warn: 2 * time.Hour, dead: 6 * time.Hour,
			fix:   "查 SG core earn worker pollRate 段（OKX 公开读限流自愈）",
			query: `SELECT max(ts) FROM md_earn_rate`},
		{name: "行情 ticks(OKX)", host: "oci", exch: "OKX", cat: "collect", fact: "md_ticks venue=okx", warn: 30 * time.Second, dead: 2 * time.Minute,
			fix: "查 OCI o-collecto tickers 订阅段（T-0132 分级面）",
			// O-47405：venue<>'mt5' 收窄 venue='okx'——MT5 户行
			// （exness/xmglobal 真域键）原被 <>'mt5' 谓词吞进 OKX 面，
			// 桥真死时 OKX 面仍绿=盲叠盲；coalesce 保 NULL 旧行=okx 语义。
			query: `SELECT max(ts) FROM md_ticks WHERE coalesce(venue,'okx')='okx'`,
			root:  "OKX公共WS簇"},
	}
}
