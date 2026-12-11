// diff_brief.go —— 账实差告警初诊装配（业主令 2026-11-10——「发现差额只报
// 发现不答钱从哪来」病灶：告警须载三事实——24h 出入金标识（外部移动钦定
// marker）、72h 簿记构成、venue-账方向。零出入金=簿记域机器定性倾向
// （残差/费用/尘归豁免+诊断径），在账=外部移动嫌疑明呈业主核验位——
// 告警即初诊非裸哨；定性/豁免/根修仍归唤知会话径不变。
package ledger

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"o/internal/platform/escpost"
)

func ledgerDiffBrief(ctx context.Context, r *Runner, acct, venue, ccy string) string {
	pool := r.pool
	mtmFn := r.mtm
	var depo, wdr float64
	_ = pool.QueryRow(ctx, `SELECT COALESCE(sum(amount) FILTER (WHERE kind='deposit'),0),
		COALESCE(-sum(amount) FILTER (WHERE kind='withdraw'),0) FROM fin_cashflow
		WHERE account_id=$1 AND ccy=$2 AND ts>now()-interval '24 hours'`,
		acct, ccy).Scan(&depo, &wdr)
	// O-38064 S4：非本位键币量不冠 $——kind 金额改「数量 币名」形
	// （qtyFmt≤8 位去尾零；本位键 $%.2f 逐字节守恒）。
	base := isBaseCCY(ccy)
	legOf := func(kind string, amt float64) string {
		if base {
			return fmt.Sprintf("%s $%.2f", kind, amt)
		}
		return fmt.Sprintf("%s %s %s", kind, qtyFmt(amt), strings.ToUpper(ccy))
	}
	var legs string
	lrows, lerr := pool.Query(ctx, `SELECT kind,sum(amount) FROM fin_cashflow
		WHERE account_id=$1 AND ccy=$2 AND ts>now()-interval '72 hours'
		GROUP BY kind ORDER BY sum(abs(amount)) DESC LIMIT 3`, acct, ccy)
	if lerr == nil {
		var ls []string
		for lrows.Next() {
			var k string
			var a float64
			if lrows.Scan(&k, &a) == nil {
				ls = append(ls, legOf(k, a))
			}
		}
		lrows.Close()
		legs = strings.Join(ls, " / ")
	}
	// 工单#35226 验收④：复报 brief 须含全成分——净额构成五件（现金流/
	// 停泊/dcd基线/原生基线/mtm）+在账豁免逐件定性，差额可逐件归名非裸差。
	var cf float64
	_ = pool.QueryRow(ctx, `SELECT COALESCE(sum(amount),0) FROM fin_cashflow
		WHERE venue=$1 AND ccy=$2 AND kind NOT IN ('earn_in','earn_out')`,
		venue, ccy).Scan(&cf)
	var mtm float64
	if mtmFn != nil {
		if mv, err := mtmFn(ctx); err == nil {
			mtm = mv[[2]string{venue, ccy}]
		}
	}
	var comp string
	if base {
		comp = fmt.Sprintf("净额构成: 现金流%.4f", cf)
	} else {
		comp = fmt.Sprintf("净额构成(%s): 现金流%s", strings.ToUpper(ccy), qtyFmt(cf))
	}
	if _, parked, dcdB, natB, err := ReconSets(ctx, pool); err == nil {
		k := [2]string{venue, ccy}
		if base {
			comp += fmt.Sprintf("+停泊%.4f+dcd基线%.4f+原生基线%.4f+mtm%.4f",
				parked[k], dcdB[k], natB[k], mtm)
		} else {
			comp += fmt.Sprintf("+停泊%s+dcd基线%s+原生基线%s+mtm%s",
				qtyFmt(parked[k]), qtyFmt(dcdB[k]), qtyFmt(natB[k]), qtyFmt(mtm))
		}
	} else {
		comp += "+构成读败(停泊/dcd/原生/mtm)"
	}
	// O-36327：豁免额=静态行+resolver 跟踪行现算——成分段显逐行
	// mode 定性（现算/锚/破带归零/回退），与 run.go 判据同源 trackedExempt。
	_, exBrief := r.trackedExemptBrief(ctx, venue, ccy, acct)
	var exN int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_known_residual
		WHERE venue=$1 AND ccy=$2 AND state='active' AND expires_at>now() AND coalesce(account_id,'')=$3`,
		venue, ccy, acct).Scan(&exN)
	if exN > 0 {
		comp += "；" + exBrief
	} else {
		comp += "；豁免在账=0"
	}
	return diffBriefText(depo, wdr, legs, ccy) + "；" + comp
}

// diffBriefText 出入金标识+72h 簿记构成段（run_test 直调锚——ccy 参
// O-38064 增：非本位键入出金/构成改币量+币名形，本位键逐字节守恒）。
func diffBriefText(depo, wdr float64, legs, ccy string) string {
	external := "24h无出入金记录→非外部移动（机器定性域：簿记残差/费用/尘）"
	if depo > 0 || wdr > 0 {
		if isBaseCCY(ccy) {
			external = fmt.Sprintf("24h出入金在账: 入+$%.2f 出-$%.2f→含外部移动嫌疑（业主可核）", depo, wdr)
		} else {
			external = fmt.Sprintf("24h出入金在账: 入+%s %s 出-%s %s→含外部移动嫌疑（业主可核）",
				qtyFmt(depo), strings.ToUpper(ccy), qtyFmt(wdr), strings.ToUpper(ccy))
		}
	}
	if legs == "" {
		legs = "近72h无现金流行"
	}
	return fmt.Sprintf("%s；72h簿记构成: %s", external, legs)
}

// alertLedgerDiff 账实差告警+升件双写（工单O-34997 双载荷落地点：
// payload=机读诊断原文只喂唤知分诊径/指纹；plain=业主面人话摘要——
// 黑话词 venue读/账本净/容差/豁免/簿记构成/recon_adjust/spot_* 永不出
// 业主面，桩测词表断言在案）。over=USD折算后判定（run.go 判据不变）。
// O-38064：dout≠nil=非本位键——币量+币名为主量（有价附≈$x.xx/无价明
// 写折不出），币量永不冠 $；dout=nil=本位键逐字节守恒。
func (r *Runner) alertLedgerDiff(ctx context.Context, acct, venue, ccy string,
	eq, net, tol, exempt, diffUSD float64, over bool,
	vLocked, lLocked float64, parts []BalPart, dout *diffOut) {
	if !over {
		return
	}
	// O-60940：差额成分行落 fin_recon_component——活钱差/锁仓漏计/真差
	// 三分机读账（over 闸内每键一行；写败只计数不炸告警径）。
	r.writeReconComponent(ctx, acct, venue, ccy, eq, net, vLocked, lLocked,
		exempt, diffUSD, dout)
	// O-53334③ 费尘分级择回（O-53707 R4——审计要求明说替代关系：
	// O-53413 滞回闸管「销案后带内振荡复火」，不管「首次小额噪声
	// 升件」两轴正交不替代；本闸=升件前置分级，残差≤ledger.fee_dust_
	// usd 且全构成可归因 24h 费腿粒度→落量表行不升件，不可归因/
	// 超阈 fail-closed 照旧走下方升件径）。
	if r.feeDustDowngrade(ctx, acct, venue, ccy, diffUSD, tol, exempt, dout) {
		return
	}
	// O-100017 在修册消费+owner 面三闸（告警失忆根修——DOGE 295.4/$13.89
	// 实证：差裁定判词在案+修票在飞，告警链零消费照发业主）：在册=抑制
	// 告警整链（册行即记录，票结/超时 expires_at 自动复火）；不在册走
	// 三闸判渡海——未知原因已由 inflightHit 覆盖，实质性/可行动见
	// ownerAlertGate（阈值=D-0050 章法同套数字单点立法）。
	inflightTicket, inflight := r.inflightHit(ctx, venue, ccy, diffUSD)
	external := r.diffExternal24h(ctx, acct, ccy)
	goOwner, gateWhy := ownerAlertGate(diffUSD, inflightTicket, inflight, external)
	if inflight {
		r.rej.Inc("diff_inflight")
		log.Printf("[ledger] 对账差在修册抑制 %s/%s diff=$%.2f——%s", venue, ccy, diffUSD, gateWhy)
		return
	}
	r.rej.Inc("diff_alert")
	// 业主令 2026-11-10：告警载初诊（出入金标识+簿记构成——
	// 「只报发现不答钱从哪来」病灶，见 diff_brief.go）。
	brief := ledgerDiffBrief(ctx, r, acct, venue, ccy)
	// O-36964：升件 note 头部白话账段（置于机读段前——业主三秒读懂
	// 差多少/差由哪几块组成/是否已豁免/要不要人动手；机读底稿段原样保留）。
	human := r.ledgerDiffHuman(ctx, acct, venue, ccy, eq, net, diffUSD, tol, exempt, parts, dout)
	raw := Diff(net, eq)
	dir := "少"
	if net > eq {
		dir = "多"
	}
	ccyU := strings.ToUpper(ccy)
	scope := fmt.Sprintf("ledger_diff_%s_%s", venue, ccy)
	var plain, head, tail string
	// O-100017 owner 三闸 actionable 文案：渡海仅在 goOwner=true（外部移动
	// 嫌疑∨>$50 请示档）——plain 尾句按行动性分档，机器定性域「不用动」
	// 只落不渡海分支（AlertPlain 不发时 plain 不出面）。
	actionNote := func() string {
		if external {
			return "近24h账上有出入金记录——请核对是否为你发起的外部移动。"
		}
		return "差额超大额阈值——请关注机器定性进展。"
	}
	if dout == nil {
		// 本位键——文案逐字节守恒（spec 硬闸；goOwner 尾句为新增可行动分档）。
		plain = fmt.Sprintf("账上记的钱比交易所实际显示%s $%.2f。初步判断：大概率是已知的计量口径不同，机器定性中——钱没丢。", dir, diffUSD)
		if goOwner {
			plain += actionNote()
		} else {
			plain += "不用动。"
		}
		head = fmt.Sprintf("账实差 $%.2f（容差 $%.2f +已定性豁免 $%.2f；venue读 %.4f vs 账本净 %.4f）→ %s",
			diffUSD, tol, exempt, eq, net, brief)
		tail = fmt.Sprintf("账实差 $%.2f（容差 $%.2f+已定性豁免 $%.2f；venue 现读 %.4f vs 账本净 %.4f）→ %s——定性归唤知会话（runbook 对账档:tools/reconview 自助面→豁免行/根修）",
			raw, tol, exempt, eq, net, brief)
	} else {
		// 非本位键——币量+币名主量：有价「（按现价约 $x.xx）」、无价
		// 「——这个币当前没有可用行情价，折不出美元金额」（O-38064 S4）。
		var pxNote string
		if dout.priced {
			pxNote = fmt.Sprintf("（按现价约 $%.2f）", dout.usd)
		} else {
			pxNote = "——这个币当前没有可用行情价，折不出美元金额"
		}
		plain = fmt.Sprintf("账上记的 %s 比交易所实际显示%s %s 个%s。原因机器在查；交易所里的余额以交易所显示为准。",
			ccyU, dir, qtyFmt(dout.qty), pxNote)
		if goOwner {
			plain += actionNote()
		}
		var diffDesc string
		if dout.priced {
			diffDesc = fmt.Sprintf("%s %s ≈$%.2f", qtyFmt(dout.qty), ccyU, dout.usd)
		} else {
			diffDesc = fmt.Sprintf("%s %s（无可用行情价）", qtyFmt(dout.qty), ccyU)
		}
		head = fmt.Sprintf("账实差 %s（容差 $%.2f +已定性豁免 $%.2f；venue读 %s %s vs 账本净 %s %s）→ %s",
			diffDesc, tol, exempt, qtyFmt(eq), ccyU, qtyFmt(net), ccyU, brief)
		tail = fmt.Sprintf("账实差 %s（容差 $%.2f+已定性豁免 $%.2f；venue 现读 %s %s vs 账本净 %s %s）→ %s——定性归唤知会话（runbook 对账档:tools/reconview 自助面→豁免行/根修）",
			diffDesc, tol, exempt, qtyFmt(eq), ccyU, qtyFmt(net), ccyU, brief)
	}
	// O-100017 三闸消费：goOwner=false 不渡海（机读升件链照走——唤知
	// 会话分诊后确需业主面时由会话径补发，不静默吞真差）。
	if goOwner {
		r.al.AlertPlain(ctx, "ledger_diff_alert", head, plain)
	} else {
		log.Printf("[ledger] 对账差不渡海 %s/%s diff=$%.2f——%s（升件链照走）", venue, ccy, diffUSD, gateWhy)
	}
	// 机读进水口：账实差=对账类升件（原径仅 Feishu 人推——
	// 「探针只上 UI 不落 ops_event=病灶」同病）。dedup=未销才抑：
	// 同窗内有未销升件不暴,销案后差仍在/新差=新事证重升。
	// O-47357：写径归 escpost.Insert 统一件——票抑闸补建（原裸 INSERT
	// 漏过工单抑闸致对账类升件不认开工单，#47358/#43866 同根实证），
	// 窗内未销去重=dedupWindow=24h。
	note := fmt.Sprintf("对账/%s: %s——%s", scope, human, tail)
	// O-53413 噪声滞回闸（费尘残差振荡复火根修——实证链 #53306 $1.54→
	// #53332 $0.55→#53384 $0.50→#53396 $0.92 二时四火，销后带内振荡
	// 每 30min 烧唤知一拍）：同 scope  trailing 窗升件史峰值成带——
	// 本次 diffUSD 未越带×滞回边（1.2）=带内振荡/持平不火只计数，
	// 增长越带才升（visibility 保存=超额新信息必达；被否径=容差上调/
	// 豁免小额——毙 visibility 治噪声=治聋）。幅度从史行 note「账实差
	// $x.xx」机读段解析（新旧行同构——human/tail 双段同值首配即中）；
	// 解析不出（非本位键异形/史行缺）=不带入带——fail-open 照火不静默。
	// O-70820 同值差 24h 一火闸（重复告警设计病根修——同币种同值差
	// ±1% 容差窗内只升一次，值变化才再升：静态疤不再每拍复烧唤知；
	// 与 noiseFloor 滞回正交——滞回管「销案后带内振荡」、本闸管
	// 「处置后同值复火」，OKB $24.90 连发实证案）。机读幅度同
	// noiseFloorAmtRx 解析口径；解析不出=不带闸照火 fail-open。
	if r.sameValueSuppress(ctx, scope, diffUSD) {
		r.rej.Inc("diff_same_value")
		log.Printf("[ledger] 对账差同值闸 %s diff=$%.2f 24h内同值已火——压火计数（值变才再升）", scope, diffUSD)
		return
	}
	if r.noiseFloorSuppress(ctx, scope, diffUSD, tol) {
		r.rej.Inc("diff_noise_floor")
		log.Printf("[ledger] 对账差噪声滞回 %s/%s diff=$%.2f 未越史带——压火计数（增长越带才升）", venue, ccy, diffUSD)
		return
	}
	_, _ = escpost.Insert(ctx, r.pool, "对账", scope, note, 24*time.Hour)
	log.Printf("ALERT [ledger] 对账差 %s/%s venue=%.4f ledger=%.4f（容差 %.2f）", venue, ccy, eq, net, tol)
}

// writeReconComponent 对拍差额成分行（O-60940 口径账——活钱差=
// (eq-vLocked)−(net-lLocked)、锁仓差=vLocked−lLocked，恒等式
// cash_diff+locked_diff=eq−net；dominant=|分量|大者，balanced=均衡
// ±1e-9——真差/复合嫌疑归唤知分诊不机判）。diff_qty 仅非本位键载
// 币量差（dout.qty），本位键 NULL 如实。
func (r *Runner) writeReconComponent(ctx context.Context, acct, venue, ccy string,
	eq, net, vLocked, lLocked, exempt, diffUSD float64, dout *diffOut) {
	cashDiff := (eq - vLocked) - (net - lLocked)
	lockedDiff := vLocked - lLocked
	dominant := "balanced"
	if math.Abs(lockedDiff) > math.Abs(cashDiff)+1e-9 {
		dominant = "locked"
	} else if math.Abs(cashDiff) > math.Abs(lockedDiff)+1e-9 {
		dominant = "cash"
	}
	var qty any
	if dout != nil {
		qty = dout.qty
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_recon_component
		(account_id,venue,ccy,venue_total,venue_locked,ledger_total,ledger_locked,
		 cash_diff,locked_diff,exempt,diff_qty,diff_usd,dominant)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		acct, venue, ccy, eq, vLocked, net, lLocked,
		cashDiff, lockedDiff, exempt, qty, diffUSD, dominant); err != nil {
		r.rej.Inc("write_err")
		log.Printf("WARN [ledger] 对拍成分行写败 %s/%s: %v", acct, ccy, err)
	}
}
