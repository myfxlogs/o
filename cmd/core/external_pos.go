package main

// external_pos.go —— O-69300 册外仓位登记件：venue_pos_beat 同源
// positions 枚举→fin_external_position upsert+stale/closed 翻牌+
// 态变量表行。登记=纯簿记零 mutating——不动仓不开仓不平仓；
// 真值源=venue /account/positions 实拍（本件不独立拉取，同拍
// positionsFn 结果复用，60s 粒度同 venue_pos_beat）。
// 防双计三闸：①own inst 排除（fin_position 在持同 inst=合并仓不可
// 分保守判 O 的——与 fin_venue_position 同判据，手动同 inst 残量
// 漏记=宁缺毋滥不双簿）；②UNIQUE(venue,dedup_key) upsert——重复
// 登记机械拒新行；③dedup_key=venue posId（空=inst|posSide 兜底）。
// 翻牌语义：positions=全量枚举——在册键连续缺席≥2拍→stale（~2min
// 瞬读毛刺不翻）；stale 持续≥24h→closed（枚举缺席 24h=venue 真
// 平仓实结——快照面无部分枚举语义）；重现→回 open（miss 清零）。

import (
	"context"
	"fmt"
	"log"
	"math"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/trading/okxexec"
)

const (
	extMissStale = 2     // 连续缺席拍数→stale
	extMissClose = 1440  // stale 持续拍数（60s×1440=24h）→closed
	extVenue     = "okx" // 本件宿点=okx positions 枚举面
	extDedupSep  = "|"
)

// extNum venue 串→*float64（空/坏/NaN=NULL 不虚构 0）。
func extNum(s string) *float64 {
	if s == "" {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) {
		return nil
	}
	return &v
}

// extDedup 册外仓防双计键——posId 优先（venue 仓位号全期唯一）；
// 空=inst|posSide 兜底（net 模式无 posId 方言防御——同 inst 同侧
// 合并视为一仓，与 venue 合并仓语义一致）。
func extDedup(p okxexec.Position) string {
	if p.PosID != "" {
		return p.PosID
	}
	return p.InstID + extDedupSep + p.PosSide
}

// extDir 归一方向——posSide long/short 直取；net 按 pos 符号定向
// （pos<0=空——hedgeOnce 同判据镜像）。
func extDir(p okxexec.Position) string {
	switch p.PosSide {
	case "long":
		return "long"
	case "short":
		return "short"
	}
	if v, err := strconv.ParseFloat(p.Pos, 64); err == nil && v < 0 {
		return "short"
	}
	return "long"
}

// extNoteRow 态变量表行——登记/翻牌全留痕（venue 实读值载 note 可复核）。
func extNoteRow(ctx context.Context, pool *pgxpool.Pool, ticket, note string) {
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('仓巡','量表',$1,$2)`, ticket, note); err != nil {
		log.Printf("[ext-pos] %s 行落败: %v", ticket, err)
	}
}

// extEventNote 态变载明行原料——venue 实读全字段可复核（禁估算值入账）。
func extEventNote(p okxexec.Position, state string) string {
	return fmt.Sprintf("册外仓%s %s %s inst=%s pos=%s side=%s avg=%s notional=%s lev=%s imr=%s liq=%s",
		state, extVenue, extDedup(p), p.InstID, p.Pos, extDir(p),
		p.AvgPx, p.NotionalUsd, p.Lever, p.Imr, p.LiqPx)
}

// enrollExternalPositions 单拍：positions 枚举→册外仓 upsert+缺席
// 翻牌。acctID 空=账户归户未解→整段跳过（同 venuePosOnce 语义——
// 册缺不猜）。own=fin_position 在持 inst 集（排除判据同
// fin_venue_position——O 自执行仓不入册防双簿）。
// 返回 error=读面败上抛；单行写败=log 续拍（下拍自愈重试）。
func enrollExternalPositions(ctx context.Context, pool *pgxpool.Pool,
	acctID string, poss []okxexec.Position, own map[string]bool) error {
	if acctID == "" {
		return nil
	}
	// 在册现状——upsert 前态对拍（enroll/stale→open 翻牌事件判据）。
	prev := map[string]string{}
	rows, err := pool.Query(ctx, `SELECT dedup_key,state
		FROM fin_external_position WHERE venue=$1 AND state<>'closed'`, extVenue)
	if err != nil {
		return fmt.Errorf("册外仓现状读败: %w", err)
	}
	for rows.Next() {
		var k, st string
		if err := rows.Scan(&k, &st); err == nil {
			prev[k] = st
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	seen := map[string]bool{}
	for _, p := range poss {
		pos, perr := strconv.ParseFloat(p.Pos, 64)
		if perr != nil || pos == 0 {
			continue // 零仓行（venue 全枚举含平仓残行）——不入册
		}
		if own[p.InstID] {
			continue // O 在持同 inst——合并仓不可分保守判 O 的（不双簿）
		}
		key := extDedup(p)
		seen[key] = true
		// imr/upl 币域守卫：仅 USDT/USD 结算近似 USD 本位——他币结算
		// 落 NULL 不冒充 usd（venue ccy 原值在 p.Ccy 可溯）。
		usdCcy := p.Ccy == "" || p.Ccy == "USDT" || p.Ccy == "USD"
		var imr, upl *float64
		if usdCcy {
			imr, upl = extNum(p.Imr), extNum(p.Upl)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO fin_external_position
			(account_id,venue,dedup_key,venue_pos_id,inst_id,inst_type,pos_side,dir,pos,
			 notional_usd,avg_px,last_px,lever,imr_usd,liq_px,mgn_ratio,upl_usd,opened_at,
			 state,miss_count,last_seen)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,'open',0,now())
			ON CONFLICT (venue,dedup_key) DO UPDATE SET
			  account_id=EXCLUDED.account_id,venue_pos_id=EXCLUDED.venue_pos_id,
			  inst_id=EXCLUDED.inst_id,inst_type=EXCLUDED.inst_type,
			  pos_side=EXCLUDED.pos_side,dir=EXCLUDED.dir,pos=EXCLUDED.pos,
			  notional_usd=EXCLUDED.notional_usd,avg_px=EXCLUDED.avg_px,
			  last_px=EXCLUDED.last_px,lever=EXCLUDED.lever,imr_usd=EXCLUDED.imr_usd,
			  liq_px=EXCLUDED.liq_px,mgn_ratio=EXCLUDED.mgn_ratio,upl_usd=EXCLUDED.upl_usd,
			  opened_at=COALESCE(fin_external_position.opened_at,EXCLUDED.opened_at),
			  state='open',miss_count=0,closed_at=NULL,last_seen=now()`,
			acctID, extVenue, key, p.PosID, p.InstID, p.InstType, p.PosSide, extDir(p), pos,
			extNum(p.NotionalUsd), extNum(p.AvgPx), extNum(p.LastPx), extNum(p.Lever),
			imr, extNum(p.LiqPx), extNum(p.MgnRatio), upl, msTime(p.CTime)); err != nil {
			log.Printf("[ext-pos] 册外仓 upsert 写败 key=%s: %v", key, err)
			continue
		}
		switch prev[key] {
		case "":
			extNoteRow(ctx, pool, "external_enroll", "入册 "+extEventNote(p, "入册"))
		case "stale":
			extNoteRow(ctx, pool, "external_enroll", "回册 "+extEventNote(p, "回册"))
		}
	}

	// 缺席翻牌——在册 open/stale 键不在本拍 seen=venue 枚举缺席：
	// miss+1，≥2 拍→stale，stale≥24h→closed（全量枚举语义下缺席
	// 持续=平仓实结）。逐行 UPDATE+事件（行数=在仓级可忽略）。
	missRows, err := pool.Query(ctx, `SELECT id,dedup_key,state,miss_count
		FROM fin_external_position
		WHERE venue=$1 AND state IN ('open','stale') AND NOT (dedup_key = ANY($2))`,
		extVenue, mapKeys(seen))
	if err != nil {
		return fmt.Errorf("册外仓缺席集读败: %w", err)
	}
	type missRow struct {
		id   int64
		key  string
		st   string
		miss int
	}
	var misses []missRow
	for missRows.Next() {
		var m missRow
		if err := missRows.Scan(&m.id, &m.key, &m.st, &m.miss); err == nil {
			misses = append(misses, m)
		}
	}
	missRows.Close()
	if err := missRows.Err(); err != nil {
		return err
	}
	for _, m := range misses {
		miss := m.miss + 1
		st := m.st
		closed := false
		switch {
		case st == "open" && miss >= extMissStale:
			st = "stale"
		case st == "stale" && miss >= extMissClose:
			st = "closed"
			closed = true
		}
		if _, err := pool.Exec(ctx, `UPDATE fin_external_position
			SET miss_count=$2, state=$3, closed_at=CASE WHEN $4 THEN now() ELSE closed_at END
			WHERE id=$1`, m.id, miss, st, closed); err != nil {
			log.Printf("[ext-pos] 缺席翻牌写败 key=%s: %v", m.key, err)
			continue
		}
		switch {
		case st == "stale" && m.st == "open":
			extNoteRow(ctx, pool, "external_stale",
				fmt.Sprintf("册外仓缺席翻 stale venue=%s key=%s 连续缺席%d拍（positions 全量枚举未见——疑似平仓/瞬读毛刺，24h 未复见判 closed）", extVenue, m.key, miss))
		case closed:
			extNoteRow(ctx, pool, "external_close",
				fmt.Sprintf("册外仓判 closed venue=%s key=%s stale持续≥%dh——venue 枚举缺席实结平仓（实现盈亏在 bills 守恒径）", extVenue, m.key, extMissClose/60))
		}
	}
	return nil
}

// mapKeys map 键集→[]string（pgx ANY 数组参——nil=空集防 IS NULL 陷阱：
// 空集时 NOT (x = ANY('{}'))=true 全中，在册行全算缺席=正确语义
// ——venue 全空仓时在册仓确实全缺席）。
func mapKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
