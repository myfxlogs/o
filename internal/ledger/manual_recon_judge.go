package ledger

// manual_recon_judge.go —— O-70340 归因判定面（manual_recon.go 拆出
// ——棘轮闸）：升件 note 机读段解析+置信分级判定（attributed 唯一
// 硬条件=本位键∧符号差可解∧未投影账单零∧恰一账户 manual 流和≈
// signedDiff；余=escalated|pending——fail-safe 禁强归因）。

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

var reconScopeRx = regexp.MustCompile(`^ledger_diff_([a-z0-9]+)_([A-Za-z0-9]+)$`)
var reconDiffURx = regexp.MustCompile(`账实差 \$([0-9]+(?:\.[0-9]+)?)`)
var reconSignedURx = regexp.MustCompile(`venue 现读 ([0-9]+(?:\.[0-9]+)?) vs 账本净 ([0-9]+(?:\.[0-9]+)?)`)
var reconDiffQtyRx = regexp.MustCompile(`账实差 ([0-9]+(?:\.[0-9]+)?) [A-Z]+`)

// reconDiffParse 升件 note 机读段解析——本位键=USD 差+符号差
// （venue−ledger）；非本位键=币量差（符号差 qty 域暂不归因——
// qtyFmt 显示精度界内不猜，fail-safe 直 escalated）。
func reconDiffParse(note string, base bool) (dUSD, dQty *float64, signed *float64, ok bool) {
	if base {
		if m := reconDiffURx.FindStringSubmatch(note); len(m) == 2 {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil {
				dUSD = &v
			}
		}
		if m := reconSignedURx.FindStringSubmatch(note); len(m) == 3 {
			v, e1 := strconv.ParseFloat(m[1], 64)
			l, e2 := strconv.ParseFloat(m[2], 64)
			if e1 == nil && e2 == nil {
				s := v - l
				signed = &s
			}
		}
		return dUSD, nil, signed, dUSD != nil && signed != nil
	}
	// 非本位键——币量差+无符号差（自动归因不启用，证据仍采集显形）。
	if m := reconDiffQtyRx.FindStringSubmatch(note); len(m) == 2 {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			dQty = &v
		}
	}
	if m := reconDiffURx.FindStringSubmatch(note); len(m) == 2 {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			dUSD = &v
		}
	}
	return dUSD, dQty, nil, false
}

// manualReconJudge 置信分级判定——attributed 唯一硬条件：
// 本位键∧符号差可解∧未投影账单零∧恰一账户 manual 流和≈signedDiff。
// 任何歧义/额不配/证据缺=escalated|pending（fail-safe 禁强归因）。
func manualReconJudge(e manualEsc, venue, ccy string, flows []mrFlow,
	positions []mrPos, unbooked []mrFlow,
	dUSD, dQty, signed *float64, diffOK bool) (verdict, kind, acct, note string) {
	if len(unbooked) > 0 {
		return "escalated", "unknown", "",
			fmt.Sprintf("venue 流水未投影 %d 笔（ingest 缺口嫌疑——自动补账禁，归 ingest 径）", len(unbooked))
	}
	if !isBaseCCY(ccy) {
		return "escalated", "unknown", "",
			"非本位键——自动归因暂钉 USD 本位面（qty 域待扩）；证据已采集留审"
	}
	if !diffOK {
		if time.Since(e.Ts) > manualReconMaxAge {
			return "escalated", "unknown", "",
				"差额机读段解析不出且超时——转人工档案"
		}
		return "pending", "unknown", "", "差额机读段缺席——候证据/候解析面"
	}
	// manual 流按账户分桶聚合——唯一候选硬条件=单账户和≈signedDiff。
	type bucket struct {
		acct    string
		manual  float64
		trading float64
		trans   float64
		other   float64
		nFlow   int
	}
	bs := map[string]*bucket{}
	for _, f := range flows {
		b := bs[f.AccountID]
		if b == nil {
			b = &bucket{acct: f.AccountID}
			bs[f.AccountID] = b
		}
		b.nFlow++
		if !f.Manual {
			b.other += f.Amount
			continue
		}
		b.manual += f.Amount
		switch {
		case manualTradeKind(f.Kind):
			b.trading += f.Amount
		case f.Kind == "deposit" || f.Kind == "withdraw" ||
			f.Kind == "owner_in" || f.Kind == "owner_out":
			b.trans += f.Amount
		default:
			b.other += f.Amount // manual 但类外（unmapped/recon_adjust 等）
		}
	}
	tol := manualReconTol(*signed)
	var hits []*bucket
	var kinds []string
	for _, b := range bs {
		if b.nFlow == 0 || absF(b.manual-*signed) > tol {
			continue
		}
		if absF(b.other) > tol {
			continue // 未互证流与候选额均显著——构成不纯不算候选（fail-safe）
		}
		// 类属定名——trading 主导=manual_close；transfer 主导=transfer；
		// 双域俱显著=mixed；纯类外=unknown（和配上但构成不明=不自动归）。
		tradingMat := absF(b.trading) > tol*0.5
		transMat := absF(b.trans) > tol*0.5
		var bk string
		switch {
		case mrNear(b.trading, b.manual, tol) && !transMat:
			bk = "manual_close"
		case mrNear(b.trans, b.manual, tol) && !tradingMat:
			bk = "transfer"
		case tradingMat && transMat:
			bk = "mixed"
		default:
			bk = "unknown"
		}
		if bk == "unknown" {
			continue // 构成不明不算候选（fail-safe）
		}
		hits = append(hits, b)
		kinds = append(kinds, bk)
	}
	if len(hits) == 1 {
		b := hits[0]
		return "attributed", kinds[0], b.acct,
			fmt.Sprintf("外部流和≈符号差（manual=%.4f signed=%.4f tol=%.4f flows=%d）",
				b.manual, *signed, tol, b.nFlow)
	}
	if len(hits) > 1 {
		return "escalated", "mixed", "",
			fmt.Sprintf("多账户候选歧义（%d 户流和均≈差额——禁强归因）", len(hits))
	}
	// 零候选——仓位证据在=manual_open 域（upl 浮盈差非现金流可归）；
	// 全无=候证据或超时终态。
	if len(positions) > 0 {
		return "escalated", "manual_open", "",
			fmt.Sprintf("册外/手动仓证据 %d 件在账——差疑=upl 浮盈域（现金流不可归，待仓平 realized 落账自闭合）", len(positions))
	}
	if len(flows) > 0 {
		return "escalated", "unknown", "",
			fmt.Sprintf("外部流 %d 笔在账但和≠符号差——真差嫌疑不归因", len(flows))
	}
	if time.Since(e.Ts) > manualReconMaxAge {
		return "escalated", "unknown", "",
			"超时未归因——转人工档案（机判域穷尽）"
	}
	return "pending", "unknown", "", "证据未至——候 bills ingest/仓位枚举拍"
}
