package main

// venue_pos_beat.go —— O-33207 B 面 OKX 手动仓在仓快照环：
// /account/positions 全枚举（posLiveFor 同源读件族）→非 O 单
// upsert fin_venue_position（mtm_off=upl 直给——venue 现成 uPnL
// 带号进对账净值，不产 mark 价假算）；快照消失→'stale' 清出。
// O 单排除序（spec 禁线）：venue 仓 instId 命中 O 在持仓集
// （fin_position 未闭）=判 O 的不入册——同 instId 合并仓不可分
// =保守判 O（手动同 inst 残量漏记=宁缺毋滥不双簿，方向安全）。
// 平仓 realized 不在此径——衍生品 bill 族 fee+trade_pnl+unmapped_bill
// 已全量守恒入账（O-10063/#14671/O-39310 在案，O/手动同径）。
// 凭据缺席/读败=跳拍不清场（fail-closed 同 MT5 openPollOnce 径）。

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"o/internal/platform/legset"
	"o/internal/trading/okxexec"
)

const venuePosEvery = 60 * time.Second // sched-exempt-ok 会话内拍（同 posLiveFor TTL 粒度）

// venuePosAcctID 账户归户——fin_account 注册表解析（venue='okx'
// sub_type='trading' active 行；册缺=跳拍不猜）。
func venuePosAcctID(ctx context.Context, pool *pgxpool.Pool) string {
	var id string
	_ = pool.QueryRow(ctx,
		`SELECT account_id FROM fin_account WHERE venue='okx' AND sub_type='trading' AND state='active' LIMIT 1`).Scan(&id)
	return id
}

// ownInsts O 在持仓 inst 集（排除判据源——fin_position 未闭态全枚举；
// 读败=err 上抛让位本拍，不 fail-open 误判手动）。
func ownInsts(ctx context.Context, pool *pgxpool.Pool) (map[string]bool, error) {
	rows, err := pool.Query(ctx,
		`SELECT DISTINCT inst_id FROM fin_position WHERE state NOT IN ('closed','orphaned')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out[s] = true
	}
	return out, rows.Err()
}

// venuePosOnce 单拍：positionsFn 枚举→排除 O 单→upsert+stale 清场
// （函数缝=桩测可注——生产径=okcli.Positions 包一层）。
func venuePosOnce(ctx context.Context, pool *pgxpool.Pool,
	positionsFn func(context.Context) ([]okxexec.Position, error), flatSeen map[string]bool) error {
	poss, err := positionsFn(ctx)
	if err != nil {
		return err
	}
	acctID := venuePosAcctID(ctx, pool)
	if acctID == "" {
		return nil
	}
	own, err := ownInsts(ctx, pool)
	if err != nil {
		return err
	}
	seen := make([]string, 0, len(poss))
	for _, p := range poss {
		if own[p.InstID] {
			continue // O 在持同 inst——合并仓不可分保守判 O 的（不双簿）
		}
		ticket := p.PosID
		if ticket == "" {
			ticket = p.InstID + ":" + p.PosSide
		}
		side := "buy"
		if p.PosSide == "short" {
			side = "sell"
		} else if p.PosSide == "net" {
			if v, perr := strconv.ParseFloat(p.Pos, 64); perr == nil && v < 0 {
				side = "sell"
			}
		}
		lots, _ := strconv.ParseFloat(p.Pos, 64)
		if lots == 0 {
			continue // 零仓行（venue 全枚举含平仓残行）——不入册
		}
		if lots < 0 {
			lots = -lots
		}
		var avgPx, upl *float64
		if v, perr := strconv.ParseFloat(p.AvgPx, 64); perr == nil {
			avgPx = &v
		}
		if v, perr := strconv.ParseFloat(p.Upl, 64); perr == nil {
			upl = &v
		}
		ccy := p.Ccy
		if ccy == "" {
			ccy = "USDT"
		}
		seen = append(seen, ticket)
		if _, err := pool.Exec(ctx, `INSERT INTO fin_venue_position
			(account_id,venue,ticket,symbol,side,lots,contract_size,open_px,open_ts,ccy,state,mtm_off,last_seen)
			VALUES($1,'okx',$2,$3,$4,$5,0,$6,$7,$8,'open',$9,now())
			ON CONFLICT (account_id,ticket) DO UPDATE SET
			  symbol=EXCLUDED.symbol,side=EXCLUDED.side,lots=EXCLUDED.lots,
			  open_px=EXCLUDED.open_px,ccy=EXCLUDED.ccy,state='open',
			  mtm_off=EXCLUDED.mtm_off,last_seen=now()
			WHERE fin_venue_position.state<>'closed'`,
			acctID, ticket, p.InstID, side, lots, avgPx,
			msTime(p.CTime), ccy, upl); err != nil {
			log.Printf("[venue-pos] okx 手动仓快照写败 票=%s: %v", ticket, err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE fin_venue_position SET state='stale'
		WHERE account_id=$1 AND venue='okx' AND state='open' AND NOT (ticket = ANY($2))`,
		acctID, seen); err != nil {
		return err
	}
	// O-69300 册外仓登记——同源 positions 枚举复用（零新增 venue 拉取）：
	// venue 实仓而 fin_position 执行面无记录者 upsert fin_external_position
	// 入合并风险面（登记=纯簿记；写败 log 续拍不炸本环）。
	if err := enrollExternalPositions(ctx, pool, acctID, poss, own); err != nil {
		log.Printf("[ext-pos] 册外仓登记拍败（下拍重试）: %v", err)
	}
	return venueFlatOrphans(ctx, pool, poss, own, flatSeen)
}

// venueFlatOrphans 外结翻牌探测（O-根修——O 在持 SWAP 乐器 venue 实读零仓
// =带外平仓/清算/外部轧平实据:实现盈亏已由 bill 守恒径入账,仓态翻牌归
// 本件——落 'orphaned' 可见态,guard 下拍收编走外结平仓恢复径。
// 生产实证:warden 误平事件后仓行晾 open 7h+零探测)。连拍确认=flatSeen
// 上拍已见过才翻（空枚举「真平∨瞬读毛刺」不可分,单拍毛刺翻全谱面太
// 大——真平下拍仍在,60s 延迟可承;复审观察①收）。开仓 90s 宽限防
// venue 枚举与 O 开仓传播竞态;同 inst 多开仓行免翻(对敲净额边例,
// 观察②);simdrill 行除外（演习账域不评）;仅 SWAP 乐器——DCD/期货
// 不在 positions 枚举面,入集=误判）。
func venueFlatOrphans(ctx context.Context, pool *pgxpool.Pool,
	poss []okxexec.Position, own map[string]bool, flatSeen map[string]bool) error {
	venueHas := map[string]bool{}
	for _, p := range poss {
		if v, err := strconv.ParseFloat(p.Pos, 64); err == nil && v != 0 {
			venueHas[p.InstID] = true
		}
	}
	flat := map[string]bool{}
	for inst := range own {
		if legset.IsSwapInst(inst) && !venueHas[inst] {
			flat[inst] = true
		}
	}
	var confirm []string
	for inst := range flat {
		if flatSeen[inst] {
			confirm = append(confirm, inst)
		} else {
			flatSeen[inst] = true
		}
	}
	for inst := range flatSeen {
		if !flat[inst] || !own[inst] {
			delete(flatSeen, inst)
		}
	}
	if len(confirm) == 0 {
		return nil
	}
	rows, err := pool.Query(ctx, `UPDATE fin_position p SET state='orphaned'
		FROM fin_strategy s
		WHERE p.strategy_ref=s.id AND p.state='open' AND s.venue='okx'
		  AND s.template_ref NOT LIKE 'simdrill%'
		  AND p.inst_id = ANY($1)
		  AND p.opened_at < now()-interval '90 seconds'
		  AND NOT EXISTS (SELECT 1 FROM fin_position p2
		    WHERE p2.inst_id=p.inst_id AND p2.state='open' AND p2.id<>p.id)
		RETURNING p.id, p.inst_id`, confirm)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var inst string
		if rows.Scan(&id, &inst) != nil {
			continue
		}
		if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,note)
			VALUES('仓巡','外结',$1)`,
			fmt.Sprintf("仓#%d %s venue实读零仓→orphaned（带外平仓显形——实现已入bill,态归guard收编）", id, inst)); err != nil {
			log.Printf("[venue-pos] 外结载明写败 pos=%d: %v", id, err)
		}
	}
	return rows.Err()
}

// msTime venue ms 串→time（空/坏=零值——open_ts 可空列容忍）。
func msTime(ms string) *time.Time {
	v, err := strconv.ParseInt(ms, 10, 64)
	if err != nil || v <= 0 {
		return nil
	}
	t := time.UnixMilli(v).UTC()
	return &t
}

// venuePosBeat OKX 手动仓快照环——首拍即跑（在仓全量回填）此后 60s。
// okcli=nil=凭据缺席整环让位（读件缺不假零——posLiveFor 同约）。
func venuePosBeat(ctx context.Context, pool *pgxpool.Pool, okcli *okxexec.Client) {
	if okcli == nil {
		return
	}
	fn := func(ctx context.Context) ([]okxexec.Position, error) {
		return okcli.Positions(ctx)
	}
	flatSeen := map[string]bool{} // 外结连拍确认态（跨拍持——瞬读毛刺单拍不翻）
	for {
		if err := venuePosOnce(ctx, pool, fn, flatSeen); err != nil && ctx.Err() == nil {
			log.Printf("[venue-pos] okx 在仓快照轮询败（下拍重试）: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(venuePosEvery): // sched-exempt-ok 会话内增量拍
		}
	}
}
