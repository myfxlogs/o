// Package report —— 经营报表（信使岗）：日/周/月三粒度聚合单源账本行
// （fin_cashflow 净额/fin_strategy 开平/fin_opp_eval 计数/fin_holding 停泊额/
// fin_ledger_snapshot 净值）→fin_report 幂等行+GET /report 取径。
// 铁律：禁账本外数字；期内零行照样出行+「本期无开平」注记。
package report

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/capscope"
)

// isNoSuchTable 42P01 域缺席判（迁移未铺=键缺席如实非读败）。
func isNoSuchTable(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "42P01"
}

// Bounds 期界。
type Bounds struct{ Start, End time.Time }

// Annualizer 年化判据注入面（O-60870——metrics.annualized 口径钉死=
// cmd/core annualJudgment 判据输入单源：分子=fin_pnl_net 策略桶窗和、
// 分母=部署本金窗时加权均值（<floor 回退 NAV，令#34702③+O-34963）。
// 返回 ann=小数比率（前端 ×100 同旧 metrics 惯例）、base=实际分母、
// tag=口径签（注入 note 用）、ok=可判。nil=年化键缺席如实不出
// （不虚计 0%——读面"—"同 annualJudgment ok=false 律）。
type Annualizer func(ctx context.Context, period string, b Bounds) (ann, base float64, tag string, ok bool)

// Gen 一期报表聚合（幂等 UPSERT）。
func Gen(ctx context.Context, pool *pgxpool.Pool, period string, b Bounds, annual Annualizer) error {
	m := map[string]any{}
	q := func(sql string, dst *float64, args ...any) {
		var v float64
		if err := pool.QueryRow(ctx, sql, args...).Scan(&v); err == nil {
			*dst = v
		}
	}
	q1 := func(sql string, dst *int, args ...any) {
		var v int
		if err := pool.QueryRow(ctx, sql, args...).Scan(&v); err == nil {
			*dst = v
		}
	}
	var net, funding, earnBal, earnStale, cumNav float64
	var opened, closed, proposed, rejected, active, alerts, capital int
	// T-0422 统一实现盈亏口径（caliber.go 单源——三面同读一式）：
	// net=期内实现盈亏（现金钉式按 occurred_at+腿/袋按 closed_at 归属）；
	// cum_nav=累计实现盈亏（全史至 b.End——旧版 class='income' 无上界
	// 吞未来行+开仓腿当亏双病灶根修）。
	net, _ = Realized(ctx, pool, b.Start, b.End)
	cumNav, _ = Realized(ctx, pool, time.Time{}, b.End)
	q(`SELECT COALESCE(sum(amount),0) FROM fin_cashflow WHERE kind='funding_settle' AND occurred_at>=$1 AND occurred_at<$2 AND ccy IN ('USDT','USD') `, &funding, b.Start, b.End)
	// 工单#20008/#16273 钦定修法：earn 余额计陈值并显式标陈额——
	// stale=venue 拉败标陈不抹值（holding/sync.go 语义），排除即
	// 离线腿按 0 计产 NAV 假跳（-3284 鬼跳#15837）；读败≠钱消失。
	q(`SELECT COALESCE(sum(amount),0) FROM fin_holding WHERE kind LIKE 'earn%'`, &earnBal)
	q(`SELECT COALESCE(sum(amount),0) FROM fin_holding WHERE kind LIKE 'earn%' AND stale`, &earnStale)
	q1(`SELECT count(*) FROM fin_strategy WHERE entered_at>=$1 AND entered_at<$2`, &opened, b.Start, b.End)
	q1(`SELECT count(*) FROM fin_position WHERE closed_at IS NOT NULL AND closed_at>=$1 AND closed_at<$2`, &closed, b.Start, b.End)
	q1(`SELECT count(*) FROM fin_opp_eval WHERE verdict='proposed' AND ts>=$1 AND ts<$2`, &proposed, b.Start, b.End)
	q1(`SELECT count(*) FROM fin_opp_eval WHERE verdict='rejected' AND ts>=$1 AND ts<$2`, &rejected, b.Start, b.End)
	q1(`SELECT count(*) FROM fin_risk_decision WHERE decision='deny' AND ts>=$1 AND ts<$2`, &alerts, b.Start, b.End)
	q1(`SELECT count(*) FROM fin_strategy WHERE state<>'retired'`, &active)
	q1(`SELECT count(*) FROM fin_cashflow WHERE kind='deposit'`, &capital)
	note := ""
	if net == 0 && opened == 0 && closed == 0 {
		note = "本期无开平/零现金流（缺席≠静默——如实出行）"
	}
	// T-0252：weekly 年化折算补齐——基数口径同 monthly 单源（lifetime fin_cashflow
	// kind=deposit 累计），同式换系数（×12→×52）；daily 不补（日年化无经济义——裁定注记）。
	// O-60870 根修：旧径=期净/终身充值×系数——分母 $47.5 万终身流水与部署
	// 本金无关，年化 -0.1% 任何合理分母拼不出（业主实证锚）。口径改钉=
	// annualJudgment 判据输入单源注入（部署窗时加权均值/floor 回退 NAV，
	// 分子 fin_pnl_net 策略桶）——第二处算式=口径漂移温床禁私造；
	// 注入缺席/不可判=键缺席如实（读面"—"非假 0%）。
	var annTag string
	if period == "weekly" || period == "monthly" {
		if annual != nil {
			if a, base, tag, ok := annual(ctx, period, b); ok {
				m["annualized"] = a
				m["capital_base"] = base
				annTag = tag
			}
		}
		if period == "weekly" && annTag != "" {
			if note != "" {
				note += "；"
			}
			note += "年化口径" + annTag // O-60870 可追溯面——分母口径签随周报
		}
		// 法证劈①成分钉（2026-11-21 浑水式法证——「策略在赚钱」假叙述：
		// 全史实现盈亏万级但策略域净额分位级,全在业主现货腿。周/月报
		// 拆 strategy_net(策略损益族 kinds)vs spot_leg_net(现货腿毛额)
		// ——盈利宣告先看成分,spot 腿收益≠策略收益,假叙述不再靠撞）。
		// O-71190：strategy_net 改吃 fin_pnl_net 正向归因策略桶单源
		// （fin_0300 钦定——减法式 kind 全集直抄会把无归因/对冲/金库
		// 损益改名策略收益；桶内 venue<>'sim'∧USDT/USD∧六kind 判别
		// 已含，本面只补窗界）。
		var stratNet, spotNet float64
		q(`SELECT COALESCE(sum(amount),0) FROM fin_pnl_net
			WHERE occurred_at>=$1 AND occurred_at<$2 `, &stratNet, b.Start, b.End)
		q(`SELECT COALESCE(sum(c.amount),0) FROM fin_cashflow c
			JOIN fin_position p ON p.id=c.position_ref
			WHERE c.kind IN ('spot_buy','spot_sell') AND p.closed_at>=$1 AND p.closed_at<$2
			AND NOT EXISTS(SELECT 1 FROM fin_strategy s WHERE s.id=p.strategy_ref
				AND s.template_ref LIKE 'simdrill%')`, &spotNet, b.Start, b.End)
		m["strategy_net"] = stratNet
		m["spot_leg_net"] = spotNet
	}
	if period == "monthly" {
		var retired int
		q1(`SELECT count(*) FROM fin_strategy_transition WHERE to_state='retired' AND ts>=$1 AND ts<$2`, &retired, b.Start, b.End)
		m["retired"] = retired
		if av, hasAnn := m["annualized"].(float64); hasAnn {
			note = fmt.Sprintf("月净=%.4f 年化=%.4f%s——赚亏/因/步三行交卷",
				net, av, annTag)
		} else {
			note = fmt.Sprintf("月净=%.4f 年化—（判据分母不可得如实缺）——赚亏/因/步三行交卷", net)
		}
	}
	// T-0305：net_vs_earn=周净利−Earn 基线（周报口径钉式逐字搬——
	// avg(net_usd,okx,USDT,近 N snap)×最新 earn rate×N/365；snap 缺=
	// 如实降精度回执 snaps 数；月度同径 30 窗）。
	if period == "weekly" || period == "monthly" {
		var days float64
		if period == "weekly" {
			days = 7
		} else {
			days = 30
		}
		var avgNet, rate float64
		var snaps int
		q1(`SELECT count(*) FROM (SELECT net_usd FROM fin_ledger_snapshot -- snapshot-audit-ok：周报口径文档钦定 Earn 基线净值源
			WHERE venue='okx' AND ccy='USDT' AND snap_date<$2
			ORDER BY snap_date DESC LIMIT $1) t`, &snaps, int(days), b.End)
		q(`SELECT COALESCE(avg(net_usd),0) FROM (SELECT net_usd FROM fin_ledger_snapshot -- snapshot-audit-ok：同上钦定源
			WHERE venue='okx' AND ccy='USDT' AND snap_date<$2
			ORDER BY snap_date DESC LIMIT $1) t`, &avgNet, int(days), b.End)
		q(`SELECT COALESCE(rate,0) FROM md_earn_rate WHERE venue='okx' AND ccy='USDT'
			ORDER BY ts DESC LIMIT 1`, &rate)
		m["net_vs_earn"] = net - avgNet*rate*days/365
		m["earn_baseline_snaps"] = snaps
	}
	// T-0029 交付物3：weekly/monthly metrics 加期内宏观事件计数（注解面
	// 顺手件——纯计数零判据触；daily 不补同周理由）。
	if period == "weekly" || period == "monthly" {
		var mev int
		// 期首日界截断根修（2026-11-09 周一红实证）：event_date=DATE
		// 对 timestamptz 界，PG 把界截回 date——「End=今天」时窗内行
		// 全排（周一 weekly/月1日 monthly 恒 0）。宏事件表=日程表，
		// 口径取全日历期：周=Start起 7 天、月=Start起整月。
		span := "7 days"
		if period == "monthly" {
			span = "1 month"
		}
		q1(`SELECT count(*) FROM md_macro_event
		    WHERE event_date>=$1::date AND event_date<($1::date+$2::interval)::date`,
			&mev, b.Start, span)
		m["macro_events"] = mev
	}
	m["net"] = net
	m["cum_nav"] = cumNav
	m["funding_income"] = funding
	m["earn_balance"] = earnBal
	m["earn_stale"] = earnStale
	if earnStale > 0 {
		if note != "" {
			note += "；"
		}
		note += fmt.Sprintf("earn余额含陈值$%.2f（venue读败标陈非零——读败≠钱消失）", earnStale)
	}
	m["opened"], m["closed"] = opened, closed
	m["proposed"], m["rejected"], m["active"], m["alerts"], m["capital_flows"] = proposed, rejected, active, alerts, capital
	// O-99980 spec⑥：资本范围四态明细随报表出账——active/retired/
	// excluded/pending 逐 scope 列示（禁止只给总额；excluded 腿如
	// Binance 负归属须显式列示非静默消失）。册缺席（迁移未铺）=
	// 键缺席如实不出；读败=注记显形不假零。
	if snap, err := capscope.Snapshot(ctx, pool); err == nil {
		m["capital_scope"] = snap
	} else if !isNoSuchTable(err) {
		if note != "" {
			note += "；"
		}
		note += "资本范围快照读败（scope 四态明细缺席——读败≠零）"
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_report(period,period_start,period_end,metrics,note)
		VALUES($1,$2,$3,$4,$5) ON CONFLICT(period,period_start) DO UPDATE
		SET period_end=EXCLUDED.period_end,metrics=EXCLUDED.metrics,note=EXCLUDED.note,generated_at=now()`,
		period, b.Start, b.End, m, note); err != nil {
		return fmt.Errorf("report upsert: %w", err)
	}
	log.Printf("[report] %s %s net=%.4f opened=%d closed=%d", period, b.Start.Format("2006-01-02"), net, opened, closed)
	return nil
}
