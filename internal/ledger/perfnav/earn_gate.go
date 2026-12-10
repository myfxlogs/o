package perfnav

import (
	"bytes"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"
)

// earn_gate.go —— Earn recon 完备性闸+A1 计费绑定（八轮 FIX2
// 成对绑定版；strike.go 拆出过行闸棘轮）。

// earnReconGates official（非 intraday）Earn 腿闸——FIX2 §2
// 双层判据：
//
// 腿级（counted∧active 腿逐条）：
//   - 任一挂 recon 的腿（含应计腿）recon.PrincipalQtyProven
//     =false→earn_principal_flow_unproven:<rsn>（case G——
//     应计腿挂 unproven recon 同拒）；
//   - recon.Asset 与腿 Asset 不等→earn_recon_asset_mismatch
//     （case I——异资产证据不得充数）；
//   - official 时 recon.EpochTS≠req.StrikeTS→
//     earn_recon_epoch_mismatch（FIX2 补件——跨 epoch recon
//     禁原样复挂次日 strike）；
//   - 计费 qty 绑定：非应计腿 AssetQty=EpochPrincipalQty、
//     应计腿 AssetQty=EpochAccruedQty，不等→
//     earn_principal_qty_mismatch_recon /
//     earn_accrual_qty_mismatch_recon。
//
// 组级（FIX2 §2.3——(Venue,AccountID,Asset) 组只要出现应计腿
// 或任一带 recon 腿即触发，组必须恰好成对）：
//   - 恰一条非应计腿且必带 recon（case E/F——无 recon 本金腿
//     不得借他腿 recon official；LegKey 前缀兜底已删——键前缀
//     身份与 evidence_ref 字符串去重同类错误）；
//   - 应计腿至多一条且必须携带与本金腿**规范 JSON 同字节**的
//     同一 recon+AssetQty=EpochAccruedQty；
//   - recon.EpochAccruedQty>0 时应计腿必填；
//   - 组内无其他计费腿；
//   - 任一不满足→earn_position_pairing_broken:<detail>
//     （case B–I 全 rejected_incomplete；case A official）。
//
// intraday shadow 探索面豁免（shadow 本就不得转正——case J）。
func earnReconGates(a *StrikeAssembly, strikeTS time.Time, intraday bool) {
	if intraday {
		return
	}
	miss := func(l InputLeg, reason string) {
		a.MissingLegs = append(a.MissingLegs, MissingLeg{
			Venue: l.Venue, AccountID: l.AccountID, Asset: l.Asset,
			ScopeState: l.ScopeState, Reason: reason,
		})
	}
	activeLegs := func() []InputLeg {
		var out []InputLeg
		for _, cl := range a.Counted {
			if cl.Counted && cl.InScope {
				out = append(out, cl.Leg)
			}
		}
		return out
	}
	legs := activeLegs()
	// ── 腿级闸 ──
	for _, l := range legs {
		r := l.EarnRecon
		if r == nil {
			continue
		}
		if !strings.EqualFold(strings.ToUpper(strings.TrimSpace(r.Asset)),
			strings.ToUpper(strings.TrimSpace(l.Asset))) {
			miss(l, "earn_recon_asset_mismatch")
		}
		if !r.PrincipalQtyProven {
			rsn := r.PrincipalUnprovenRsn
			if rsn == "" {
				rsn = "unproven"
			}
			miss(l, "earn_principal_flow_unproven:"+rsn)
		}
		if r.EpochTS.IsZero() || !r.EpochTS.Equal(strikeTS.UTC()) {
			miss(l, "earn_recon_epoch_mismatch")
		}
		if l.SourceType == SrcEarnAccrual {
			if r.EpochAccruedQty == nil || l.AssetQty == nil ||
				l.AssetQty.Cmp(r.EpochAccruedQty) != 0 {
				miss(l, "earn_accrual_qty_mismatch_recon")
			}
		} else if r.EpochPrincipalQty == nil || l.AssetQty == nil ||
			l.AssetQty.Cmp(r.EpochPrincipalQty) != 0 {
			miss(l, "earn_principal_qty_mismatch_recon")
		}
	}
	// ── 组级成对绑定闸：(Venue,AccountID,Asset) ──
	type member struct {
		leg     InputLeg
		accrual bool
	}
	gmap := map[string][]member{}
	var gkeys []string
	for _, l := range legs {
		key := l.Venue + "|" + l.AccountID + "|" +
			strings.ToUpper(strings.TrimSpace(l.Asset))
		if _, ok := gmap[key]; !ok {
			gkeys = append(gkeys, key)
		}
		gmap[key] = append(gmap[key], member{
			leg:     l,
			accrual: l.SourceType == SrcEarnAccrual,
		})
	}
	sort.Strings(gkeys) // MissingLegs 序确定性
	for _, key := range gkeys {
		ms := gmap[key]
		trig := false
		for _, m := range ms {
			if m.leg.EarnRecon != nil || m.accrual {
				trig = true
				break
			}
		}
		if !trig {
			continue
		}
		var nonAccr, accr []InputLeg
		for _, m := range ms {
			if m.accrual {
				accr = append(accr, m.leg)
			} else {
				nonAccr = append(nonAccr, m.leg)
			}
		}
		rep := ms[0].leg // MissingLeg 归属腿=组内首腿
		broken := func(detail string) {
			miss(rep, "earn_position_pairing_broken:"+detail)
		}
		if len(nonAccr) != 1 {
			broken("non_accrual_leg_count=" + strconv.Itoa(len(nonAccr)))
			continue
		}
		if len(accr) > 1 {
			broken("accrual_leg_count>1")
			continue
		}
		p := nonAccr[0]
		pr := p.EarnRecon
		if pr == nil {
			broken("principal_recon_absent")
			continue
		}
		accrued := pr.EpochAccruedQty
		if accrued != nil && accrued.Sign() > 0 && len(accr) == 0 {
			broken("accrual_required_epoch_accrued_positive")
			continue
		}
		if len(accr) == 1 {
			al := accr[0]
			switch {
			case al.EarnRecon == nil:
				broken("accrual_recon_absent")
			case !sameEarnRecon(al.EarnRecon, pr):
				broken("accrual_recon_differs")
			case accrued == nil || al.AssetQty == nil ||
				al.AssetQty.Cmp(accrued) != 0:
				broken("accrual_qty_mismatch")
			}
		}
	}
}

// sameEarnRecon 规范 JSON 同字节判定（FIX2 §2.3——应计腿与本金腿
// 必须携带同一 recon；big.Rat 经 TextMarshaler+time.UTC 序列化天
// 然 canonical，PrincipalFlows 已 canonical sort）。
func sameEarnRecon(a, b *EarnEpochRecon) bool {
	if a == nil || b == nil {
		return false
	}
	ab, err := json.Marshal(a)
	if err != nil {
		return false
	}
	bb, err := json.Marshal(b)
	if err != nil {
		return false
	}
	return bytes.Equal(ab, bb)
}
