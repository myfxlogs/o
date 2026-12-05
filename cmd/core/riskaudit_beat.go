// riskaudit_beat.go —— 仓位风险审计量表帧（工单O-54618 B5）：
// 装配=raBuild 单源（face 同消费）；指纹=量化排噪幂等（gaugeDue
// 同纹抑径——价格微动不落帧，风险真变必落）；拍距=riskaudit.
// beat_minutes 键（缺省 30min）；读面帧非升件量表只记账零动作。
package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"time"
)

// raNum 机读浮点——NaN=na（禁 0 冒充不可测）。
func raNum(v float64) string {
	if math.IsNaN(v) {
		return "na"
	}
	return fmt.Sprintf("%.2f", v)
}

// riskAuditBeat 仓位风险审计量表拍——装配→指纹闸→量表落账。
func (c coreService) riskAuditBeat(ctx context.Context) {
	every := 30 * time.Minute
	if c.cfg != nil {
		if v, err := c.cfg.GetInt("riskaudit.beat_minutes"); err == nil && v > 0 {
			every = time.Duration(v) * time.Minute
		}
	}
	r := c.raBuild(ctx)
	fp := r.fp()
	if !gaugeDue(ctx, c, "position_risk_audit", fp, every) {
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "v=%s atoms=%d missing=%d nav=%s navok=%t margin_u=%s over=%d near=%d",
		fp, len(r.atoms), r.missing, raNum(r.nav), r.navOK, raNum(r.marginU),
		r.over, r.near)
	if len(r.warns) > 0 {
		fmt.Fprintf(&b, " warns=%s", strings.Join(r.warns, ","))
	}
	for _, f := range r.fams {
		fmt.Fprintf(&b, " fam[%s]={atoms=%d un=%s cap=%s util=%s %s miss=%d}",
			f.Fam, f.Atoms, raNum(f.UnitN), raNum(f.NCap), raNum(f.CapUtil),
			f.CapState, f.Missing)
	}
	for _, a := range r.atoms {
		fmt.Fprintf(&b, " %s={k:%s fam:%s venue:%s inst:%s dir:%s g:%s un:%s r:%s ml:%s f:%s q:%s}",
			a.Key, a.Kind, a.Fam, a.Venue, a.Inst, a.Dir, raNum(a.Gross),
			raNum(a.UnitN), raNum(a.RUnit), raNum(a.MaxLoss), raNum(a.ImpliedF),
			strings.Join(a.Quality, "+"))
	}
	if r.mining != nil { // O-69300 件③——矿存敞口区量表段（exogenous_input 口径显式）
		fmt.Fprintf(&b, " mining={inv_btc:%s inv_usd:%s share:%s yld:%s ledger:%s hedge:%s sysnet:%s net:%s q:%s}",
			raOptNum(r.mining.InventoryBtc), raOptNum(r.mining.InventoryUsd),
			raOptNum(r.mining.OwnerShare), raOptNum(r.mining.DailyYieldBtc),
			raOptNum(r.mining.LedgerBtc), raOptNum(r.mining.HedgeShortUsd),
			raOptNum(r.mining.SystemNetUsd), raOptNum(r.mining.NetExposureUsd),
			strings.Join(r.mining.QualityFlags, "+"))
	}
	if _, err := c.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测席','量表','position_risk_audit',$1)`, b.String()); err != nil {
		log.Printf("[beat] riskaudit 写败: %v", err)
	}
}
