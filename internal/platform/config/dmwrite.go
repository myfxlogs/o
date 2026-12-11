// dmwrite.go —— DM 写域闸+自治写径（T-0376 业主令：「如何去赚」全参数域归
// 机器自主；业主面=凭证/资金上限/停机总闸/对账/通知通道 fail-closed 不可达——
// 锚④静态断言+测试钉）。分册正本=scripts/config-write-domain.tsv，本件
// dmWritableGlobs/ownerKeyGlobs 同集镜像（漂移=check_config_write_domain.sh
// 闸红）。写径=单事务三拍：域闸→app_config upsert（generation bump/
// config_changed notify 触发器原生——热启链零改）→ops_event `参数调整` 行
// （参数/旧值/新值/证据锚必携——自主≠无账，周评审 T-0360 对账复核）。
package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"

	"github.com/jackc/pgx/v5"
)

// 写域二分（T-0376 分册两类——机读口径与 TSV 类列同字面）。
const (
	DomainDM    = "dm"    // DM/系统全权（每次自调必落 ops_event 参数调整行）
	DomainOwner = "owner" // 业主面——DM 写径不可达（锚④）
)

// dmActor DM 写径 app_config updated_by 身份（审计列留痕——T-0178 律）。
const dmActor = "决策席-DM写径"

// dmWritableGlobs —— dm 类通配（分册 dm 行同集镜像；顺序无关——凭证形
// regex 前置硬拒、owner 行次之，本集末查）。
var dmWritableGlobs = []string{
	"research.*",                        // 评估阈/族参数/扫描族启停
	"guard.*",                           // 守仓参数（flip/breakeven/max_hold——执行域）
	"invest.lifecycle.*",                // 放行线+paper→probe→live 判据值
	"invest.paper.*",                    // paper 仓位判定
	"scout.*",                           // venue 测榜参数
	"lifecycle.*",                       // 生命周期 TTL/冷却族
	"probe.fasttrack_*",                 // O-41014 probe 直通闸四键（enabled/score/notional/max_open）
	"strategy.*",                        // 降级 TTL 族
	"gate.kill.*",                       // 族级风险停机闸（退役闸族——T-0312 白名单续认）
	"exec.*",                            // 执行参数（探针仓位/超时/冷却/cfd_map）
	"funding.scan_timeout_s",            // funding 扫描超时
	"funding.margin_borrow_stale_hours", // margin-short 借币证据新鲜度窗（O-39460）
	"funding.margin_borrow_max_apr",     // margin-short 借币息尖峰闸（O-39460）
	"funding.margin_min_loan_usd",       // margin-short 可借额度下限（O-39460）
	"margin.collect_ivl_s",              // margin-short 采集/息腿/健康闸拍距（O-40707）
	"margin.exec_enabled",               // margin-short 执行径总闸——前置三件实证全通仍缺省false待命（O-40707）
	"margin.ratio_warn",                 // margin-short 负债/抵押比预警线（O-40707）
	"margin.ratio_kill",                 // margin-short 负债/抵押比平仓序触发线（O-40707）
	"margin.max_open_usd",               // margin-short 单仓借币名义上限（O-40707）
	"margin.flatten_max_fails",          // margin-short flatten 序连击封顶升件闸（O-41350）
	"margin.flatten_retry_ivl_s",        // margin-short flatten_failed 重试防抖间隔（O-41350）
	"margin.collateral_reserve_usd",     // margin 抵押保底 USD——exec_enabled∧低于此=泊资+停扫（O-41364）
	"hedge.*",                           // BTC挖矿对冲覆盖件自参数（O-41030——inst_id/ratio/拍距/死区/陈旧阈/告警间隔/paused指令闸）
	"directive.*",                       // 业主指令机嫁面键域（O-70310——gate.*闸自身参数/游标；指令嫁闸目标键归各自域）
	"riskunit.*",                        // 风险单位 shadow 旁路参数（O-54602——度量层键域：shadow 拍参/ref_f 网格/族-inst R_unit 种子）
	"grid.inventory.*",                  // 网格库存 skew 代理 observe 参数（O-54607——target/band/action 三键观察档影子件）
	"evidence.ladder.*",                 // 证据→规模阶梯 shadow 判据键域（O-54608 C1——四维阈值/regime带/滞回拍数/档封顶；shadow 旁路零闸接）
	"ladder.*",                          // 规模阶梯 active 执行面键域（O-70510 C2——ladder.cap.<fam>.usd 族级仓位帽/ladder.st.<fam> 执档/ladder.stt.<fam> 入档时戳；机器自裁写径唯一 DMSet）
	"c2.*",                              // C2 激活闸+执行参数键域（O-70510——c2.active 总闸/c2.cooldown_hours/c2.retire_days/c2.shadow_days/c2.min_frames；机器自裁域）
	"riskcap.*",                         // 组合风险帽 shadow 度量键域（O-54610 B3——四维帽值/锁仓溢价/U上限/相关阈/簇名单/拍距/stale阈；shadow 旁路零闸接）
	"allocin.*",                         // 引擎输入卡 shadow 度量键域（O-54616 D1——六维估算参数：容量参与率/量窗/stale阈+流动性类常量+拍距；shadow 旁路零闸接）
	"allocator.*",                       // shadow 组合分配器键域（O-60750 D2——weight.l0-l4 证据权重/风险/簇帽/拍距/stale阈；shadow 旁路零闸接）
	"riskaudit.*",                       // 仓位风险审计读面键域（O-54618 B4——beat_minutes 拍距+near_cap_util 近帽阈；纯读面零闸接）
	"cmc.write.trigger_interval_sec",    // 条件单监控拍距秒（O-54615——30~60s 界内 dm 自调）
	"gapscan.scan_timeout_s",            // gap 扫描超时
	"oppsurface.scan_timeout_s",         // 机会面扫描超时（O-49732）
	"dm.hunger.*",                       // 饥饿响应自参数（检测窗）
	"dispatch.*",                        // 派发超龄守望探针阈（O-70580——dispatch.stale_hours 缺省4h回退径）
	"cognition.budget.tripped",          // 预算熔断置位键（O-59240——系统闸写只停不复;复位=业主显式写径）
	"selfstate.esc_cluster.*",           // 自态账升件聚类窗/截断（O-39420）
	"explore.*",                         // 探索普查细胞自参数（O-39480——decomp 阈/普查拍距净估spread样本升件上限）
	"earn.auto_purchase_enabled",        // 闲置金 Earn 自动转入（资金运用重排）
	"earn.sweep_whitelist",              // Earn 扫袋白名单（T-0439 计价币放行线）
	"earn.residual_clear_min_usd",       // 杂币实存即清粉尘阈（T-0439 闸值族）
	"earn.residual_clear_halted",        // 残币处置停摆键（工单#22248①——置位即零动钱）
	"earn.tier2_enabled",                // O-70470 tier2 收益层总闸（缺省播种 true——停部署=显式置 false）
	"earn.tier1_reserve_usd",            // O-70470 tier1 活期流动性备付保底（T+0 应战硬约束）
	"earn.tier2_max_usd",                // O-70470 tier2 部署总额上限
	"earn.tier2_clip_usd",               // O-70470 tier2 单笔截量（分散部署节拍）
	"earn.tier2_min_apr",                // O-70470 tier2 最低年化分数阈
	"earn.tier2_min_dist_pct",           // O-70470 tier2 卖 put 安全边际分数阈（接盘风险闸）
	"trx.floor_pct",                     // Tron 质押保底率（Earn 族）
	"trx.vote_enabled",                  // Tron 投票开关（Earn 族）
	"trx.vote_max_rebal_per_day",        // Tron 再平衡频次（Earn 族）
	"trx.poll_seconds",                  // Tron 轮询间隔（Earn 族）
	"ledger.fee_dust_usd",               // 费尘分级阈（O-53707 R4 择回 O-53334——可归因费粒度降量表行）
	"verify.test_slots",                 // 验证车道数（O-70110——check_all go test N 槽信号量车道数，钳[1,5]，缺省2）
	"okxws.tick_scan_s",                 // 粗扫节拍秒（T-0401 两级采集制——60s 钦定值覆写键）
	"okxws.kline_watchlist",             // 日K观察名单（业主令 2026-11-15 感知面扩集——破活跃集闭环失明，DM 可自扩）
	"okxws.kline_topn",                  // 日K宇宙动扩额度（工单#18314①——volCcy24h 降序 topN 并扫集,0=关）
	"okxws.kline_census_hours",          // 全 USDT-SWAP 普查降频时（工单#18314②——零量新上补盲,0=关）
	"okxws.kline_spot_topn",             // 现货-USDT对动扩额度（O-41366——volCcy24h 降序 topN 并扫集,缺省100,0=关）
	"okxws.kline_spot_census_hours",     // 全-USDT现货普查降频时（O-41366——现货长尾补盲,缺省0=关）
	"deploy.*",                          // 部署窗（o-core 换件集中放件时窗——工单#25760）
	"okxgrid.snap_sec",                  // venue原生bot监控拍秒（工单#25840）
	"okxgrid.max_invest_usd",            // 单bot投入帽（工单#25840——业主闸下二次保险）
	"okxgrid.kill_stop_type",            // 拔线回收形（工单#25840——1卖基币/2留基币）
	"okxgrid.harvest_min_usd",           // 收割阈（工单#25840——withdraw-income 触发阈）
	"okxgrid.verdict_enabled",           // bot判官环开关（业主令2026-11-21全域自判——判据O自定）
	"okxgrid.stop_loss_frac",            // 判平亏穿线frac×投额
	"okxgrid.stop_patience_h",           // 亏穿持续窗小时
	"okxgrid.stop_warmup_h",             // 判官热身期小时
	"okxgrid.scale_min_age_h",           // 判加最小单龄小时
	"okxgrid.scale_min_tier",            // 判加规模阶梯档下限（O-70510——档名词表归 evladder 单源）
	"okxgrid.scale_apr_min",             // 判加网格APR阈
	"okxgrid.scale_float_max_frac",      // 判加浮亏界frac×投额
	"okxgrid.scale_size_usd",            // 判加平行单投入USDT
	"okxgrid.agg_invest_max_usd",        // 聚合投入帽USDT（机器线内护栏非业主键）
	"okxgrid.harvest_cooldown_s",        // 收割冷却秒
	"okxgrid.band_blown_enabled",        // 破带判官开关（工单O-62131——缺省false机制先落）
	"okxgrid.band_blown_depth",          // 破带界外深度阈frac
	"okxgrid.band_blown_d1_confirms",    // 破带持续确认=近N根已确认1D收盘全界外
	"okxgrid.band_blown_base_frac",      // 破带存货阈=基币市值占估值下限
	"annualized.*",                      // 年化判据参数（deploy_floor_usd=部署本金口径下限——工单O-34963）
}

// ownerKeyGlobs —— 业主面键（分册 owner 行同集镜像；与 dm 集不交——交叠=闸红）。
var ownerKeyGlobs = []string{
	"risk.max_notional_usd",                       // 资金上限（锚④硬界）
	"risk.kill_switch",                            // 舰队停机总闸（guard 自动翻位径不受限）
	"risk.dir.*",                                  // 方向书子预算（棒3——毕业供数归业主）
	"ledger.recon_tol_usd",                        // 对账容差（红线三）
	"feishu.chat_id",                              // 业主通知通道
	"feishu.sys_chat_id",                          // 系统通知通道（业主令 2026-11-15 双频——运行/在办富卡）
	"notify.*",                                    // 通知投递面
	"feed.*",                                      // 呈现层开关面（O·动叙事模式——业主消费面非钱径）
	"trx.stake_address",                           // 资金去向地址
	"trx.rental_payers",                           // 资金对手方注册表
	"bridge.*",                                    // 采集基建面（fail-closed）
	"calendar.*",                                  // 宏观日历面（fail-closed）
	"cmc.ws_disabled",                             // 采集基建面（fail-closed）
	"cmc.ws_base",                                 // WS 端点拓扑（cmcweb 中继径覆写——基建面）
	"cmc.rest_base",                               // REST 端点拓扑（cmcweb 页内 fetch 代理径——基建面）
	"cmc.write.max_units",                         // 写面单笔上限 units（O-54612——爆炸半径帽归业主）
	"net.budget_kbps",                             // 带宽预算（基建面）
	"mt5.gateway_addr",                            // 网关拓扑（基建面）
	"mt5.gateway_fallbacks",                       // 网关备用址链（基建面——JSON 字符串列）
	"trx.grpc_endpoint",                           // Tron RPC 拓扑（基建面）
	"okx.symbols",                                 // 采集宇宙清单（GetStringList 数组键——基建面）
	"okx.depth5.symbols",                          // books5 深度标的集（O-41376 自 bridge.* 迁出——枚举污染根修）
	"md.t0.cohort",                                // T0 cohort 证据册（O-100006——mdsnap 自写快照，采集基建面）
	"perfnav.strike_gate.ccys",                    // official strike前置闸 artifact 币集（O-100022——闸参数属②闭合裁定面非自主域）
	"mt5.symbols",                                 // 采集宇宙清单（GetStringList 数组键——基建面）
	"mt5.tick_dead_sec",                           // OnQuote 死流活性阈秒（O-34264——基建自愈面）
	"mt5.sess_probe_every",                        // 会话活性探针拍距秒（O-70740——conn 半开检出基建自愈面,缺省60s）
	"readcred.entitlement",                        // 读凭据权限白名单（访问控制面——fail-closed）
	"repair.feeds",                                // 采集臂修复注册表（基建自愈面——白名单在码面）
	"repair.guard",                                // 修复环闸参数（配额闸防风暴）
	"ops.unit_registry",                           // 建制单元注册表（工单#26444——基建审计轨面）
	"ops.cron_manifest",                           // 器官产出账名单（O-38640——宿主 cron/systemd 巡检面）
	"ops.organ_max_age_h",                         // 器官陈龄阈小时（O-38640——同族阈键）
	"mining.*",                                    // 矿存敞口外生输入（O-69300——裁定面维护非系统自估）
	"venue.expansion.paused",                      // venue扩面红线暂停闸（O-70070——新开户/KYC请托全局抑发,业主翻键径）
	"okxgrid.live_switch",                         // venue原生bot真钱拉起首闸（工单#25840——手动期业主令显式放，fail-closed）
	"research.binance_dci.exec_templates",         // 币安DCI自动申购授权名单（O-52778——真钱自动花哪类钱=业主裁#51029，非「如何去赚」参数）
	"cognition.autonomy.enabled",                  // 自主LLM唤起总开关（O-59240——业主复位面;缺省false冻结位）
	"cognition.budget.daily_prompt_tokens",        // 日prompt_delta上限（O-59240——export口径候选8M）
	"cognition.budget.daily_sessions",             // 日自主会话合计上限（O-59240——五类合计候选12）
	"cognition.budget.session_max_steps",          // 续会话步阈（O-59240——达阈禁--continue）
	"cognition.budget.session_max_prompt_tokens",  // 续会话prompt阈（O-59241——达阈禁--continue,候选8M）
	"cognition.budget.inflight_max_prompt_tokens", // 在飞硬帽prompt阈（O-60720——初值2M=日额25%）
	"cognition.budget.inflight_max_steps",         // 在飞硬帽steps阈（O-60720——初值60）
	"cognition.budget.inflight_max_wallclock_s",   // 在飞硬帽墙钟阈（O-60720——初值1800s,export不可读时恒守）
	"cognition.budget.inflight_burn_p90_tok_s",    // 在飞帽量测缺席期墙钟当量换算率（O-60780——equiv=prompt帽÷burn_p90,初值4800）
	"cognition.inflight.cache_discount",           // 在飞帽cache-read成本折扣（O-68533 L1——weighted=(ctx−cached)+cached×d,缺省0.1业主钉值）
	"cognition.model.triage",                      // 常规扫描/await批量模型档（O-59241——候选swe-2-1-high）
	"cognition.model.deep",                        // 钱径复杂诊断深审模型档（O-59241——候选swe-2-1-max）
	"cognition.budget.dream_daily_tokens",         // 做梦日prompt帽（O-60770——400K=醒着日预算5%,DM写径不可达）
	"cognition.prompt.mode",                       // 冷启注入模式（O-60770——full影子期/card迁移态,翻切归业主显式写径）
	"cognition.budget.self_floor_sessions",        // 自我连续性预算底会话数（O-73678——role=self保底层,键缺=无底fail-closed）
	"cognition.budget.self_floor_prompt_tokens",   // 自我连续性预算底日prompt量（O-73678——初值30M≈5-6场triage薄拍）
}

// credentialRE 凭证形键硬拒（先于一切通配——任何键形含凭证词即 owner；
// 与 check-env-reads 凭据域口径同族：trx.trongrid_api_key/cmc.account_id
// 实证在册键）。
var credentialRE = regexp.MustCompile(
	`(?i)(api_?key|secret|token|passphrase|password|account_id|private_key)`)

// ClassifyKey 键域判定（dm|owner）。判定序=凭证形硬拒→owner 行→dm 行→
// 未登记 fail-closed 归 owner（新键须入册，缺册=DM 不可写）。
func ClassifyKey(key string) string {
	if credentialRE.MatchString(key) {
		return DomainOwner
	}
	for _, g := range ownerKeyGlobs {
		if m, _ := path.Match(g, key); m {
			return DomainOwner
		}
	}
	for _, g := range dmWritableGlobs {
		if m, _ := path.Match(g, key); m {
			return DomainDM
		}
	}
	return DomainOwner
}

// DMWriteResult 写径结果（Old=nil=首写无旧行）。
type DMWriteResult struct {
	Key     string
	Old     json.RawMessage // 缺行=nil
	New     json.RawMessage
	Changed bool
}

// DMSet DM 写径唯一入口（域闸 fail-closed+单事务三拍；直写 SQL 绕闸=违例
// ——分册 owner 类/未登记键一律拒）。evidence=判词证据锚（禁空——无证据
// 不自调）；ticket=归属票号（ops_event 行携，常设环携环票号）。
func (c *Client) DMSet(ctx context.Context, key string, value json.RawMessage,
	evidence, ticket string) (*DMWriteResult, error) {
	if ClassifyKey(key) != DomainDM {
		return nil, fmt.Errorf("%s: 写域外（分册 owner 类/未登记——DM 写径 fail-closed）", key)
	}
	if err := validScalar(value); err != nil {
		return nil, fmt.Errorf("%s: %w", key, err)
	}
	if err := CheckValueDomain(key, value); err != nil {
		return nil, fmt.Errorf("%s: 值域闸拒——%w", key, err)
	}
	if evidence == "" {
		return nil, fmt.Errorf("%s: 证据锚缺席——无证据不自调", key)
	}
	if ticket == "" {
		return nil, fmt.Errorf("%s: 归属票号缺席——审计行必携出处", key)
	}
	tx, err := c.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("dmset begin: %w", err)
	}
	defer tx.Rollback(ctx)
	var old json.RawMessage
	err = tx.QueryRow(ctx,
		`SELECT value FROM app_config WHERE key=$1 FOR UPDATE`, key).Scan(&old)
	hasOld := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("dmset read old: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO app_config(key,value,updated_by)
		VALUES($1,$2::jsonb,$3)
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value,updated_by=EXCLUDED.updated_by`,
		key, string(value), dmActor); err != nil {
		return nil, fmt.Errorf("dmset write: %w", err)
	}
	oldDisp := "∅"
	if hasOld {
		oldDisp = string(old)
	}
	note := fmt.Sprintf("key=%s 旧=%s 新=%s 证据=%s", key, oldDisp, string(value), evidence)
	if _, err := tx.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES($1,$2,$3,$4)`,
		dmActor, "参数调整", ticket, note); err != nil {
		return nil, fmt.Errorf("dmset audit row: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("dmset commit: %w", err)
	}
	return &DMWriteResult{Key: key, Old: old, New: value,
		Changed: !hasOld || string(old) != string(value)}, nil
}

// validScalar 标量契约守（T-0018：JSON 原生类型——数字/布尔/字符串三形；
// object/array/null/双编码=结构性异类拒——audit_app_config_types 普查口径
// 前移到写径）。
func validScalar(value json.RawMessage) error {
	var v any
	if err := json.Unmarshal(value, &v); err != nil {
		return fmt.Errorf("非法 JSON: %w", err)
	}
	switch v.(type) {
	case string, float64, bool:
		return nil
	default:
		return fmt.Errorf("非标量形（%T——数字/布尔/字符串三形外拒）", v)
	}
}
