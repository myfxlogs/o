// dsfresh_registry.go —— 数据集注册表（O-60910 钉①）：md_*/fin_* 采集面
// 逐表登记——表名|鲜度查询|期望 TTL|生产单元|要害级。种子=2026-12-04
// 现存采集表全量普扫（SG 可见面 21 md_*+fin_* 采集候选逐表过堂）；
// TTL 按采集节奏定（连续流=拍距×裕、日频=26h+、低频=拍×6）。
// 登记边界：钱径账/事件日志（cashflow/execution/position/bill/slip/
// alert/push/loan 类）不属采集面归对账探针族不入册；D-0008-A 快照
// 禁表名（lint 名单三件）cmd/ 引用即拒=结构性不入册；watch=false=
// 登记不探——事件驱动稀疏/静态日历/他探已覆/PG-md 正本面本 cell
// 不可见，边界全在 note 钉死（增删面=改本册，禁散写探针）。
package main

import "time"

// dsEntry 数据集注册表行。query=返 *time.Time 鲜度查询（max 鲜度列——
// recv_ts 优先于业务 ts：结算/事件戳可未来化或陈旧语义不一）；
// units=生产单元 roster 席名（fin_employee_registry.last_beat 心跳层
// ——双因分立判据面；空=心跳面缺无法分因）；crit=要害级载 note
// （要害|常态|低频——§5a 断流恒升件要害级不分级判）；watch=false
// =登记不探。
type dsEntry struct {
	name  string
	query string
	ttl   time.Duration
	units []string
	crit  string
	watch bool
	note  string
}

// dsFeeds 数据集注册表全集（种子普扫落册——watch=true=本 cell 在探面）。
var dsFeeds = []dsEntry{
	// ── md_* SG 可见面（镜像+本侧自产混合——鲜度=SG 消费面所见即地真）──
	{name: "md_ticks", query: `SELECT max(recv_ts) FROM md_ticks`, ttl: 30 * time.Minute,
		units: []string{"行情巡", "汇市巡"}, crit: "要害", watch: true,
		note: "OKX+MT5 桥双源 ticks——healthComps 2min 面级已覆，本行=表级网"},
	{name: "md_mark_index", query: `SELECT max(recv_ts) FROM md_mark_index`, ttl: 30 * time.Minute,
		units: []string{"行情巡"}, crit: "要害", watch: true,
		note: "mark/index-tickers WS 全量——同上表级网"},
	{name: "md_funding", query: `SELECT max(recv_ts) FROM md_funding`, ttl: 3 * time.Hour,
		units: []string{"行情巡"}, crit: "常态", watch: true,
		note: "recv_ts 鲜度锚（ts=未来结算拍不可用）；8h 结算窗静默容忍"},
	{name: "md_klines", query: `SELECT max(recv_ts) FROM md_klines`, ttl: 12 * time.Hour,
		units: []string{"行情巡", "汇市巡"}, crit: "常态", watch: true,
		note: "OKX+MT5 双源 K 线——1D 棒 roll 间 recv 可陈，12h 宽限"},
	{name: "md_signal", query: `SELECT max(ts) FROM md_signal`, ttl: time.Hour,
		units: []string{"信号蒸馏", "行情巡"}, crit: "常态", watch: true,
		note: "kind 混合面——表级 max 只捕全族齐停；kind 级死归 healthComps 蒸馏四面"},
	{name: "md_tick_scan", query: `SELECT max(recv_ts) FROM md_tick_scan`, ttl: 30 * time.Minute,
		units: []string{"行情巡"}, crit: "常态", watch: true,
		note: "粗扫 60s REST tickers——repair.feeds dead_sec=600 已挂重启臂，本行=升件网"},
	{name: "md_account_events", query: `SELECT max(ts) FROM md_account_events`, ttl: 30 * time.Minute,
		units: []string{"私流守", "汇市巡"}, crit: "常态", watch: true,
		note: "私有流+MT5 事件混合——account 频道连续帧保鲜；order_profit 空仓静默是频道级语义非本表"},
	{name: "md_dcd_product", query: `SELECT max(ts) FROM md_dcd_product`, ttl: 3 * time.Hour,
		units: []string{"投影官"}, crit: "要害", watch: true,
		note: "O-60920 定案=桥谓词窄于消费非采集死——OCI 扫 44k 行鲜、SG 冻 11-10 因 product_id=ANY(活策略) 集空(326 策全退役)；修=qDcd 加 BTC-USD-C 消费臂(btcdisp 全集消费面)；SG 心跳=投影官"},
	{name: "md_earn_rate", query: `SELECT max(ts) FROM md_earn_rate`, ttl: 12 * time.Hour,
		units: []string{"配管"}, crit: "常态", watch: true,
		note: "earn worker 现率采样——healthComps dead=6h 已覆，本行=表级网"},
	{name: "md_equity_curve", query: `SELECT max(ts) FROM md_equity_curve`, ttl: 26 * time.Hour,
		units: []string{"信使"}, crit: "常态", watch: true,
		note: "NAV 日拍+guard ddline 兜底双写——信使死 guard 仍可写故宽限 26h"},
	{name: "md_eval_pulse", query: `SELECT max(refreshed_at) FROM md_eval_pulse`, ttl: time.Hour,
		units: []string{"投影官"}, crit: "常态", watch: true,
		note: "projector eval 脉冲聚合写——O-60920 复核=健康(31 行 refreshed 分钟级鲜,工单「全空」系误报);评臂级活性归 pulse_gate 闸"},
	// ── fin_* 采集面（外采数据集——事件驱动/钱径账不入册见尾部 watch=false 段）──
	{name: "fin_cmc_prices", query: `SELECT max(fetched_at) FROM fin_cmc_prices`, ttl: 30 * time.Minute,
		units: []string{"CMC CFD 采集", "CMC 浏览器中继"}, crit: "常态", watch: true,
		note: "CMC 中继→采集双段链——任一断=数据停；双席心跳分因"},
	{name: "fin_cmc_positions", query: `SELECT max(fetched_at) FROM fin_cmc_positions`, ttl: 30 * time.Minute,
		units: []string{"CMC CFD 采集", "CMC 浏览器中继"}, crit: "常态", watch: true, note: ""},
	{name: "fin_cmc_account_summary", query: `SELECT max(fetched_at) FROM fin_cmc_account_summary`, ttl: 30 * time.Minute,
		units: []string{"CMC CFD 采集", "CMC 浏览器中继"}, crit: "常态", watch: true, note: ""},
	{name: "fin_cmc_history", query: `SELECT max(fetched_at) FROM fin_cmc_history`, ttl: 30 * time.Hour,
		units: []string{"CMC CFD 采集"}, crit: "低频", watch: true,
		note: "账史面低频——57 行量级按需/日频拉取，TTL 宽限"},
	{name: "fin_trx_account", query: `SELECT max(fetched_at) FROM fin_trx_account`, ttl: 30 * time.Minute,
		units: []string{"TRX 链上采集"}, crit: "常态", watch: true, note: ""},
	{name: "fin_trx_witness", query: `SELECT max(fetched_at) FROM fin_trx_witness`, ttl: 30 * time.Minute,
		units: []string{"TRX 链上采集"}, crit: "常态", watch: true, note: ""},
	{name: "fin_trx_vote_apr", query: `SELECT max(fetched_at) FROM fin_trx_vote_apr`, ttl: 30 * time.Minute,
		units: []string{"TRX 链上采集"}, crit: "常态", watch: true, note: ""},
	{name: "fin_trx_vote_apr_top", query: `SELECT max(fetched_at) FROM fin_trx_vote_apr_top`, ttl: 30 * time.Minute,
		units: []string{"TRX 链上采集"}, crit: "常态", watch: true, note: ""},
	{name: "fin_trx_txs", query: `SELECT max(ts) FROM fin_trx_txs`, ttl: 6 * time.Hour,
		units: []string{"TRX 链上采集"}, crit: "常态", watch: true,
		note: "fetched_at 恒 epoch 未用——鲜度锚=tx 业务 ts（列坑在案不修表）"},
	{name: "fin_host_metrics", query: `SELECT max(ts) FROM fin_host_metrics`, ttl: 10 * time.Minute,
		units: nil, crit: "常态", watch: true,
		note: "三机主自报 30s 拍无席位心跳面；selfprobe HOSTMETRICS 已覆细面，本行=表级网"},
	{name: "md_margin_borrow", query: `SELECT max(ts) FROM md_margin_borrow`, ttl: 30 * time.Minute,
		units: []string{"o-core"}, crit: "常态", watch: true,
		note: "O-60920 复活——marginBeat 采集细胞 300s 拍；死因=venue 方言变 max-loan ccy-only 形 50014 instId 必填(11-27 起全币跳)；修=MaxLoanCcy 改 ccy+instId=<ccy>-USDT+mgnCcy 全参形按(ccy,sell)取行；心跳=o-core 席(细胞内嵌活=心跳活数据停归下游堵)"},
	{name: "fin_report", query: `SELECT max(generated_at) FROM fin_report`, ttl: 26 * time.Hour,
		units: []string{"信使"}, crit: "常态", watch: true, note: "经营报表日拍"},
	{name: "fin_venue_symbols", query: `SELECT max(last_seen) FROM fin_venue_symbols`, ttl: 14 * time.Hour,
		units: []string{"接市官"}, crit: "常态", watch: true,
		note: "onboard censusEvery=6h 节流重涂——14h=拍×2+裕"},
	{name: "fin_opp_eval", query: `SELECT max(ts) FROM fin_opp_eval`, ttl: 12 * time.Hour,
		units: nil, crit: "常态", watch: true,
		note: "多臂产线无单一心跳面（评臂级活性归 pulse_gate）；本行=表级总网"},
	// ── watch=false 登记不探段（普查覆盖率=全量，探测面按语义裁）──
	{name: "md_liquidation", watch: false, note: "清算事件流稀疏——表级龄不判（时有时无=设计）"},
	{name: "md_macro_event", watch: false, note: "O-60920 定案=健康设计静默——静态日历(event_date 语义无鲜度列)；ffcal 拉取活(9 行)+seed 30 行,未来 60d 有 5 事件;消费面 macro_remind/ctx/gradgate 在案"},
	{name: "md_macro_event_ts", watch: false, note: "O-99585 第十桥表——FF周历事件驱动写(macroKind 三类周空=设计静默,received_ts 间歇陈不判);闸消费面 macroEventGate 精确窗,桥断 fail-closed 日粒度兜底不判死;桥存活面归 projector_silent+ctx 断供探针"},
	{name: "md_calendar_pull", watch: false, note: "feedstale 探（观测盲/CALENDAR-FEED 24h）已覆"},
	{name: "md_calendar_push", watch: false, note: "日历推送日志事件驱动"},
	{name: "md_regime_fact", watch: false, note: "O-60920 定案=待议——analyst LLM 臂 11-09 停写(双侧同冻);写径=LLM 判词产 md_regime_fact/memo,机械 regime 量表面(regime/regime_due/digest 日拍)另链活;复活归 LLM 缝接通裁定非机械修"},
	{name: "md_regime_memo", watch: false, note: "同上——LLM 缝缺守位设计缺席"},
	{name: "md_regime_push", watch: false, note: "regime 推送日志事件驱动"},
	{name: "md_venue_req_push", watch: false, note: "venue 请求推送日志事件驱动"},
	{name: "md_open_interest", watch: false, note: "O-60920 定案=待议——PG-md OIPoller 活(560 行 300s 拍鲜,信封误解已修 #36961);SG 双生表空且全仓零消费面(读者=零)——消费面落地再议桥注册,现不造无消费面镜像"},
	{name: "md_books", watch: false, note: "PG-md 正本面——本 cell（SG 池）不可见"},
	{name: "md_ctx_fact", watch: false, note: "PG-md 正本面——ctx 断供探针（selfprobe CTX-*）已覆源面"},
	{name: "md_daily_snapshot", watch: false, note: "PG-md 正本面——本 cell 不可见"},
	{name: "md_eval_beat", watch: false, note: "PG-md 正本面——脉搏经 projector→md_eval_pulse 已覆"},
	{name: "md_opt_instruments", watch: false, note: "PG-md 正本面——本 cell 不可见"},
	{name: "md_opt_snapshot", watch: false, note: "PG-md 正本面——本 cell 不可见"},
	{name: "md_opt_summary", watch: false, note: "PG-md 正本面——本 cell 不可见"},
	{name: "md_opt_ticker", watch: false, note: "PG-md 正本面——本 cell 不可见"},
	{name: "md_repair_log", watch: false, note: "repair 落账表非采集面"},
	{name: "md_repair_test_feed", watch: false, note: "repair 测试面非采集面"},
	{name: "md_venue_funding", watch: false, note: "PG-md 正本面——本 cell 不可见"},
	{name: "fin_venue_bill", watch: false, note: "venue 账单事件驱动——交易静默期零写=设计"},
	{name: "fin_venue_position", watch: false, note: "持仓驱动面——空仓期 last_seen 自然陈不判"},
	{name: "fin_slip_sample", watch: false, note: "滑点样本事件驱动（成交才产）"},
	{name: "fin_price_alert", watch: false, note: "价警事件驱动"},
	{name: "fin_sub_request", watch: false, note: "子请求事件驱动"},
	{name: "fin_paper_fill", watch: false, note: "纸面成交事件驱动"},
	{name: "fin_exec_drill", watch: false, note: "演习事件驱动"},
	{name: "fin_forward_check", watch: false, note: "远期验证窗事件驱动（38d 陈=窗未到期）"},
	{name: "fin_symbol_dialect", watch: false, note: "方言核验事件驱动（symbol 变更才验）"},
	{name: "fin_venue_candidate", watch: false, note: "上岗候选状态机事件面——9.5d 陈=无在办候选=设计"},
	{name: "fin_margin_loan", watch: false, note: "margin 借贷事件面——零行=无在贷=设计空态"},
}
