package main

// hedge_tail.go —— O-41030 拍尾账簿面（hedge.go 拆分——行数棘轮）：
// exec 事实行+gap/cost 两账，与 hedge.go 调仓主径分离。

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
)

// hedgeExecRow 调仓事实行（量表面——venue 定态如实载不簿记仓：
// 仓簿记=venue_pos_beat fin_venue_position 快照面）。
func hedgeExecRow(ctx context.Context, pool *pgxpool.Pool, instID, side string,
	qtyBTC float64, clOrdID, state string) {
	note := fmt.Sprintf("hedge exec %s %s %.6fBTC clOrdId=%s %s", instID, side, qtyBTC, clOrdID, state)
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测席','量表','hedge_exec',$1)`, note); err != nil {
		log.Printf("[hedge] exec 行落败: %v", err)
	}
}

// hedgeBeatTail 拍尾两账：①覆盖缺口告警——库存>0∧空仓≈0 且本拍无
// 调仓腿在途→量表行显形（间隔键防刷屏；对冲失灵不静默）；②日摊成
// 本行——20h 无行→fin_venue_bill inst 域 24h fee/pnl 聚合（资金费/
// 手续费真账本在 bills 管道守恒，本行=inst 域显式口径，O 同 inst
// 混入已在 note 标注非仓级归因）。
func hedgeBeatTail(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client,
	instID string, inv, ratio, shortBTC float64, adjusted, paused bool) error {
	// paused=业主指令收紧态（O-70310）——覆盖缺口是指令本意非失灵，
	// gap 告警抑制防假警报刷屏；日摊成本行照走（持仓事实不受指令闸影响）。
	if !paused && inv > 0 && shortBTC <= 0 && !adjusted {
		ivl, err := cfg.GetFloat("hedge.gap_alert_ivl_s")
		if err != nil {
			return fmt.Errorf("hedge.gap_alert_ivl_s 键不可读: %w", err)
		}
		var last *time.Time
		_ = pool.QueryRow(ctx, `SELECT max(ts) FROM ops_event
			WHERE event='量表' AND ticket='hedge_gap'`).Scan(&last)
		if last == nil || time.Since(*last).Seconds() > ivl {
			if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
				VALUES('探测席','量表','hedge_gap',$1)`,
				fmt.Sprintf("hedge 覆盖缺口：库存 %.6fBTC>0 而空仓=0——对冲失灵显形（目标 %.6f；本拍无调仓腿在途）", inv, inv*ratio)); err != nil {
				log.Printf("[hedge] gap 告警行落败: %v", err)
			}
		}
	}
	var costN int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='hedge_cost' AND ts>now()-interval '20 hours'`).Scan(&costN); err != nil {
		return fmt.Errorf("hedge_cost 新鲜度读败: %w", err)
	}
	if costN > 0 {
		return nil
	}
	var fee, pnl float64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(fee),0), COALESCE(sum(pnl),0)
		FROM fin_venue_bill WHERE inst_id=$1 AND ts>now()-interval '24 hours'`, instID).
		Scan(&fee, &pnl); err != nil {
		return fmt.Errorf("hedge_cost 账单聚合读败: %w", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测席','量表','hedge_cost',$1)`,
		fmt.Sprintf("hedge 日摊成本：%s 24h fee=%.4f pnl=%.4f（inst 域聚合——对冲腿独用口径，O 同 inst 活动混入偏大；资金费/手续费真账在 fin_cashflow bills 管道守恒）", instID, fee, pnl)); err != nil {
		return fmt.Errorf("hedge_cost 行落败: %w", err)
	}
	return nil
}
