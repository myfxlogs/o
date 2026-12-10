// metric_beats.go —— 量表探群（非升件量表拍——feed_esc.go 棘轮线满,
// 量表拍群整件落此,语义/调用序与 feed_esc 原挂点同）。
package main

import (
	"context"
	"time"
)

// metricBeats 量表拍群——非升件件（量表帧/日行照/账房对账/器官帧),
// 与升件探同拍同序,挂点=feed 拍环末位。
func (c coreService) metricBeats(ctx context.Context, deadSince map[string]time.Time) {
	c.armedDistanceBeat(ctx)            // 量表探（非升件——armed 距阈日行照）
	c.ownerLedgerBeat(ctx)              // 量表探（业主令账+点破率曲线日行照）
	c.ownerModelBeat(ctx, deadSince)    // 懂你模型帧(棒4——请托结局谱∪点破域谱+reask_denied 探)
	c.profitDailyBeat(ctx)              // 量表探（盈利报告日行照——业主唯一例行读件）
	c.selfStateBeat(ctx)                // 量表探（自态账——会话冷启动即读件,工单#10358 C）
	c.booksBeat(ctx, deadSince)         // 账房（ΔNAV三桶对账+鬼账升件,业主令11-12立件）
	c.pnlAttrBeat(ctx, deadSince)       // 策略盈亏归因（11-12①——分列+账房咬合,账房器官零改动）
	c.famEdgeBeat(ctx, deadSince)       // 族证据账（O-52776——按日聚类量表,证据非判据）
	c.evladderBeat(ctx)                 // 证据→规模阶梯 shadow（O-54608 C1——四维判级+档建议量表,零闸接）
	c.evlAcceptBeat(ctx)                // 阶梯验收审计（O-60490——已发帧判据复算对拍量表,只读零闸接）
	c.riskcapBeat(ctx)                  // 组合风险帽 shadow（O-54610 B3——四维集中度读数量表,超帽只记账零动作）
	c.allocinBeat(ctx)                  // 引擎输入卡 shadow（O-54616 D1——六维卡量表,零闸接零决策）
	c.selfAwareBeat(ctx)                // 自我意识器官帧（工单#13540 业主令件——本体觉三问量表）
	c.regimeBeat(ctx)                   // 世模环境帧（棒3——市场态量表,世面=冷启动即见件）
	c.regimeShadowCheck(ctx, deadSince) // 网格×regime 影子账（O-60880——观测量表帧零交易变更;不接线明示;feed_esc棘轮线满迁本群）
	c.seatKpiBeat(ctx)                  // 各岗KPI量表（工单#19121——唤知钦定八口径日行照）
	c.inferLoopBeat(ctx, deadSince)     // 举一反三消费环+慧量表（工单#27050——fin_eng_lesson pending 终态分流+智慧占比第四翼）
	c.hypothesisRecallBeat(ctx)         // adopted 卡回访闸（O-54617——未消费降回 parked+血缘覆盖率账）
	c.riskAuditBeat(ctx)                // 仓位风险审计量表帧（O-54618 B5——五源原子+族帽+质量标量表；零闸接）
	c.allocShadowBeat(ctx)              // shadow 组合分配建议帧（O-60750 D2——应配vs实配差分量表,零执行零闸接）
	c.ladderExecBeat(ctx)               // 规模阶梯 active（O-70510 C2——七档状态机→ladder.cap 写径;active 闸=c2.active 缺省 shadow-validate 对照拍）
	c.instcensusEscCheck(ctx)           // venue 新品普查（O-60810——instrument集×名册对拍升件;feed_esc棘轮线满迁本群,同拍同序）
	c.scopeAuditBeat(ctx, deadSince)    // 资本范围 SSOT 错标对拍（O-99980——fin_account/roster×fin_capital_scope 三册交叉升件）
	c.perfnavStrikeBeat(ctx)            // performance NAV strike（O-100003——UTC00:00 official 窗+intraday shadow 4h 拍；读件缺席整让位）
	c.perfnavReportBeat(ctx)            // performance NAV report 分列行（O-100003 B6——六指标+scope 四态 ops_event 量表）
}
