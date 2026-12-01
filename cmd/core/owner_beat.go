// owner_beat.go —— 业主令账+点破率量表探（escLoop 同拍载，业主令 2026-11-11）：
// 「业主令」一等工作面的账页——开账令件/点破率曲线日行照，进 relay digest
// （量表类自动面）。令件=seat='业主' event='升件' 行（#8957 先例钦定径：
// 业主口述令当场写升件进队,禁落处置note/draft孤儿——事实行不进工作队=
// 接令不成立,#9483 进水口触发档孤儿 20h 实证）。
// 点破率=自我意识收敛真度量：业主被迫发令移机的频率应单调下行,
// 曲线读法载 note 自释。
package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const ownerBeatEvery = 20 * time.Hour

// ownerLedgerBeat 量表拍——业主令开账/点破率 7d×前7d→指纹闸→量表行。
func (c coreService) ownerLedgerBeat(ctx context.Context) {
	var openN, closed7d, spot7d, spotPrev7d int
	var oldest *time.Time
	// 开账令件=业主升件无引证行（处置/恢复 引用 升件#id——recoverNote 同键）。
	if err := c.pool.QueryRow(ctx, `SELECT count(*), min(e.ts) FROM ops_event e
		WHERE e.seat='业主' AND e.event='升件'
		AND NOT EXISTS (SELECT 1 FROM ops_event x WHERE x.ts>e.ts
			AND x.event IN ('处置','恢复')
			AND x.note ~ ('升件#'||e.id::text||'([^0-9]|$)'))`).
		Scan(&openN, &oldest); err != nil {
		return // 读件败本拍让位
	}
	// 7d 落账=引证过的业主升件。
	if err := c.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event e
		WHERE e.seat='业主' AND e.event='升件' AND e.ts>now()-interval '7 days'
		AND EXISTS (SELECT 1 FROM ops_event x WHERE x.ts>e.ts
			AND x.event IN ('处置','恢复')
			AND x.note ~ ('升件#'||e.id::text||'([^0-9]|$)'))`).
		Scan(&closed7d); err != nil {
		return
	}
	// 点破率曲线——业主发令移机频（7d×前7d 对拍；下行=沉默面收敛）。
	if err := c.pool.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE ts>now()-interval '7 days'),
		count(*) FILTER (WHERE ts<=now()-interval '7 days')
		FROM ops_event WHERE seat='业主' AND event='升件'
		AND ts>now()-interval '14 days'`).Scan(&spot7d, &spotPrev7d); err != nil {
		return
	}
	// 类=点破真口径（判据三分契约——30d 载 类=点破 升件行计数=成年判据
	// ①分子;A5 实证旧式数的是全量业主升件非点破:两数并存,7d 对拍=
	// 沉默面收敛信号照旧,类点破=真判据。未标默认喂料=历史行结构性
	// 低估窗,随新标行积累转正）。
	var poke30d int
	if err := c.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='升件' AND ts>now()-interval '30 days'
		AND note LIKE '%类=点破%'`).Scan(&poke30d); err != nil {
		return
	}
	fp := fmt.Sprintf("%d|%d|%d", openN, spot7d, poke30d)
	if !gaugeDue(ctx, c, "owner_ledger", fp, ownerBeatEvery) {
		return
	}
	old := "—"
	if oldest != nil {
		old = oldest.UTC().Format("01-02")
	}
	note := fmt.Sprintf("v=%s 业主令账: 开账%d件(最陈%s) 7d落%d件 | 点破率 7d=%d 前7d=%d 类点破30d=%d——业主被迫发令移机频应单调下行(盲区收敛度;上行=沉默面新出须普查;类点破=成年判据①真分子,历史行默认喂料不入)",
		fp, openN, old, closed7d, spot7d, spotPrev7d, poke30d)
	if _, err := c.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('探测席','量表','owner_ledger',$1)`,
		note); err != nil {
		return
	}
}

// profitDailyBeat 盈利报告日行（业主令 2026-11-11⑤：盈利方式为系统域,
// 业主唯一常态读面=盈利报告）——净产出口径单源 fin_pnl_net（工单#34619：损益六kind∧USDT/USD域∧
// position_ref NULL现货腿排除——账外资产转换不计业绩；Earn息不入账已剔）。日行=业主
// 唯一例行读件,负值不另告警（stall 面归 commercial 探针,本件纯账页）。
func (c coreService) profitDailyBeat(ctx context.Context) {
	var net24, net30 float64
	var openPos, liveN int
	if err := c.pool.QueryRow(ctx, `SELECT
		(SELECT COALESCE(sum(amount),0) FROM fin_pnl_net
			WHERE occurred_at>now()-interval '24 hours'),
		(SELECT COALESCE(sum(amount),0) FROM fin_pnl_net
			WHERE occurred_at>now()-interval '30 days'),
		(SELECT count(*) FROM fin_position WHERE state<>'closed'),
		(SELECT count(*) FROM fin_strategy WHERE state IN ('live','probe')) `).
		Scan(&net24, &net30, &openPos, &liveN); err != nil {
		return // 读件败本拍让位
	}
	fp := fmt.Sprintf("%.2f|%.2f|%d", net24, net30, openPos)
	if !gaugeDue(ctx, c, "profit_daily", fp, ownerBeatEvery) {
		return
	}
	// vs 目标8%——总纲钦定线同框（业主令 11-11⑩：目标数摆眼前不靠记性；
	// 令#34702③年化分母=部署本金窗时加权均值+O-34963下限补丁：部署
	// <floor 回退 NAV 口径——判据输入单源 annualJudgment，读面签随口径）。
	// 判据无据→"—"不虚计。
	now := time.Now()
	ann, annOK, annTag := c.annualJudgment(ctx,
		now.Add(-30*24*time.Hour), now, net30, 30)
	target := " 年化—vs目标≥8%" + annTag
	if annOK {
		target = fmt.Sprintf(" 年化%.2f%%vs目标≥8%%%s", ann, annTag)
	}
	note := fmt.Sprintf("v=%s 盈利报告: 24h净%.4f 30d累%.4f 在仓%d live+probe%d%s——纯账页件,空转/负产出告警面归 commercial 探针%s",
		fp, net24, net30, openPos, liveN, target, c.bucketSeg30(ctx))
	if _, err := c.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('探测席','量表','profit_daily',$1)`,
		note); err != nil {
		return
	}
}

// bucketSeg30 分桶30d读面行（O-52775——净值口径收窄策略桶后,非策略
// 成本在账页仍见其归属显形不显形混淆;息=fin_cashflow kind='interest'
// venue<>'sim' 30d 合计仅展示不入任何判据——canon
// econ-earn-interest-as-strategy-profit）。零值桶不显;读败=空串
// fail-open 同本文件惯例;指纹不含本段防噪声重报。
func (c coreService) bucketSeg30(ctx context.Context) string {
	sums := map[string]float64{}
	rows, err := c.pool.Query(ctx, `SELECT bucket,sum(amount) FROM fin_pnl_bucket
		WHERE occurred_at>now()-interval '30 days' GROUP BY bucket`)
	if err != nil {
		return ""
	}
	for rows.Next() {
		var b string
		var s float64
		if rows.Scan(&b, &s) == nil {
			sums[b] = s
		}
	}
	rows.Close()
	var interest float64
	_ = c.pool.QueryRow(ctx, `SELECT coalesce(sum(amount),0) FROM fin_cashflow
		WHERE kind='interest' AND venue<>'sim' AND occurred_at>now()-interval '30 days'`).
		Scan(&interest)
	var segs []string
	if s, ok := sums["strategy"]; ok && (s > 0.005 || s < -0.005) {
		segs = append(segs, fmt.Sprintf("策略%+.2f", s))
	}
	for _, kn := range pnlBucketNames {
		if s, ok := sums[kn.key]; ok && (s > 0.005 || s < -0.005) {
			segs = append(segs, fmt.Sprintf("%s%+.2f", kn.name, s))
		}
	}
	if interest > 0.005 || interest < -0.005 {
		segs = append(segs, fmt.Sprintf("息%+.2f", interest))
	}
	if len(segs) == 0 {
		return ""
	}
	return "｜分桶30d: " + strings.Join(segs, " ")
}
