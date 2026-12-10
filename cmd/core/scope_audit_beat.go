// scope_audit_beat.go —— 资本范围 SSOT 错标探针（O-99980 spec④）。
// fin_capital_scope=资本判据唯一权威后，fin_account/fin_venue_roster
// 降 operational metadata——两册与 SSOT 漂移=错标在烧（Exness 实证：
// fin_account active 宣称活资本而业主已裁定退役，NAV 静默漏腿）。
// 四错标面升件：①账册 active 但 scope 缺席（SSOT 无覆盖=隐式多源
// 回潮）；②scope active 但账册无 active 配对；③roster active 但
// scope 全非 active；④scope active+trade_allowed 但 venue 无 roster
// active 配对（凭据/可读面缺席同族——roster=venue 可读性
// operational 面）。operational 态与资本生命周期解耦——fin_account
// active+scope retired 系合法分歧（Exness 实证形：账户 operational
// 真值保留，资本判据归 scope），不报。
package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// scopeAuditBeat 资本范围错标对拍——每拍枚举三册交叉，漂移行
// escEdgeUV 升件（指纹=scope_id 集——同因同签抑火复绿销）。
// fin_capital_scope 缺席/读败=查询败早退（探针自身盲不假报）。
func (c coreService) scopeAuditBeat(ctx context.Context, deadSince map[string]time.Time) {
	// ① fin_account active 但 scope 缺席——SSOT 无覆盖的活跃账户
	// =隐式多源回潮（新账户登记漏资本裁定）。operational 态与资本
	// 生命周期解耦：active+retired/excluded/pending 均合法分歧不报
	// （binance excluded、exness retired 但账册 operational active
	// 设计内——退役≠归属改道，封户走 Retire 操作员径）。
	rows, err := c.pool.Query(ctx,
		`SELECT a.account_id FROM fin_account a
		 LEFT JOIN fin_capital_scope s ON s.scope_id=a.account_id
		 WHERE a.state='active' AND s.scope_id IS NULL`)
	if err != nil {
		return
	}
	var misAcct []string
	for rows.Next() {
		var acct string
		if rows.Scan(&acct) == nil {
			misAcct = append(misAcct, acct+"=<缺席>")
		}
	}
	rows.Close()
	if len(misAcct) > 0 {
		fp := "acct:" + strings.Join(misAcct, ",")
		c.escEdgeUV(ctx, deadSince, "对账", "capital_scope_account", fp, true, func() string {
			return fmt.Sprintf("资本范围错标：fin_account active 但 scope 缺席（SSOT 无覆盖）——%s（SSOT=fin_capital_scope，账册 active 不再作资本判据）",
				strings.Join(misAcct, "、"))
		})
	} else {
		c.escEdgeUV(ctx, deadSince, "对账", "capital_scope_account", "-", false, func() string { return "" })
	}

	// ② scope active+o_capital ↔ fin_account 无 active 配对（场外
	// venue:<v> scope 豁免——无账户行设计内）
	rows2, err := c.pool.Query(ctx,
		`SELECT s.scope_id FROM fin_capital_scope s
		 WHERE s.lifecycle_state='active' AND s.capital_role='o_capital'
		   AND s.scope_id NOT LIKE 'venue:%'
		   AND NOT EXISTS (SELECT 1 FROM fin_account a
		     WHERE a.account_id=s.scope_id AND a.state='active')`)
	if err == nil {
		var misScope []string
		for rows2.Next() {
			var id string
			if rows2.Scan(&id) == nil {
				misScope = append(misScope, id)
			}
		}
		rows2.Close()
		if len(misScope) > 0 {
			fp := "scope:" + strings.Join(misScope, ",")
			c.escEdgeUV(ctx, deadSince, "对账", "capital_scope_orphan", fp, true, func() string {
				return fmt.Sprintf("资本范围孤儿：scope active+o_capital 但 fin_account 无 active 配对——%s（活资本宣称无账册载体=错标反向）",
					strings.Join(misScope, "、"))
			})
		} else {
			c.escEdgeUV(ctx, deadSince, "对账", "capital_scope_orphan", "-", false, func() string { return "" })
		}
	}

	// ③④ roster active venue ↔ scope 全非 active / scope active+trade
	// _allowed venue 无 roster active 配对
	rows3, err := c.pool.Query(ctx,
		`SELECT venue FROM fin_venue_roster WHERE state='active'`)
	if err != nil {
		return
	}
	var rosterVenues []string
	for rows3.Next() {
		var v string
		if rows3.Scan(&v) == nil {
			rosterVenues = append(rosterVenues, v)
		}
	}
	rows3.Close()

	var misRoster, noRoster []string
	for _, v := range rosterVenues {
		// roster active 但 scope 有 retired 且零 active=venue 退役漂移
		// （excluded/pending=业主资本裁定 operational 面仍活不报——
		// binance excluded+roster active 设计内分歧非错标）。
		var retired, live int
		c.pool.QueryRow(ctx,
			`SELECT count(*) FILTER (WHERE lifecycle_state='retired'),
			        count(*) FILTER (WHERE lifecycle_state='active')
			 FROM fin_capital_scope WHERE venue=$1`, v).Scan(&retired, &live)
		if retired > 0 && live == 0 {
			misRoster = append(misRoster, v)
		}
	}
	// ④ scope active+trade_allowed 的 venue 无 roster active
	var srows []struct{ venue, sid string }
	srowsQ, err := c.pool.Query(ctx,
		`SELECT scope_id,venue FROM fin_capital_scope
		 WHERE lifecycle_state='active' AND decision_role='trade_allowed'`)
	if err == nil {
		for srowsQ.Next() {
			var sid, v string
			if srowsQ.Scan(&sid, &v) == nil {
				srows = append(srows, struct{ venue, sid string }{v, sid})
			}
		}
		srowsQ.Close()
	}
	rosterSet := map[string]bool{}
	for _, v := range rosterVenues {
		rosterSet[v] = true
	}
	seen := map[string]bool{}
	for _, s := range srows {
		if !rosterSet[s.venue] && !seen[s.venue] {
			seen[s.venue] = true
			noRoster = append(noRoster, s.venue+"("+s.sid+")")
		}
	}
	if len(misRoster) > 0 {
		fp := "roster:" + strings.Join(misRoster, ",")
		c.escEdgeUV(ctx, deadSince, "对账", "capital_scope_roster", fp, true, func() string {
			return fmt.Sprintf("资本范围错标：venue roster active 但 scope 全非 active——%s（roster=operational metadata，scope=资本判据——roster 活宣称与 SSOT 退役裁定冲突）",
				strings.Join(misRoster, "、"))
		})
	} else {
		c.escEdgeUV(ctx, deadSince, "对账", "capital_scope_roster", "-", false, func() string { return "" })
	}
	if len(noRoster) > 0 {
		fp := "noroster:" + strings.Join(noRoster, ",")
		c.escEdgeUV(ctx, deadSince, "对账", "capital_scope_noroster", fp, true, func() string {
			return fmt.Sprintf("资本范围错标：scope active+trade_allowed 但 venue 无 roster active 配对——%s（可读面/凭据缺席疑——SSOT 宣称可交易而 venue 面无载体）",
				strings.Join(noRoster, "、"))
		})
	} else {
		c.escEdgeUV(ctx, deadSince, "对账", "capital_scope_noroster", "-", false, func() string { return "" })
	}
}
