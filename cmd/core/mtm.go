package main

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// mtmReader 对账净值偏移读件（venue×ccy——T-0087 现货全值并轨遗存）：
// 现货腿持真币=加全值 sign×sz×qty_base 原币量入基币键（买入现金流已计
// 流出，币量项补资产本金——venue 基币现金/ledger 原币腿同径币量对拍）。
// 工单#58664 现金基对拍根修——合约 upl/手动仓浮盈发射全割退役：
// 对账=现金基不变量（venue 侧 cashBal/balance 不含浮盈——restlive
// #58664+venue_readers #54944 同基），upl 浮盈两侧同不入；原 T-0076
// 合约增量 upl+O-33207 手动仓浮盈镜像（含#53748 鲜 mark 重算优先链）
// 在现金基下永无对侧=纯测量错位噪声源（volatile 小币 ±2~4 振荡假差
// #58544/#58645 实证）， upl 面归权益闸/NAV 径（position_pnl.go）
// 非对账径——#53748 错位修被本票吸收取代（upl 永不入对账=错位绝根，
// 不再需要同刻对齐）。cfd 户注记同前：cfd 品种非 -SWAP 命名在本读件
// 下结构性零偏移=设计有意（#54944）。
func mtmReader(pool *pgxpool.Pool,
) func(ctx context.Context) (map[[2]string]float64, error) {
	return func(ctx context.Context) (map[[2]string]float64, error) {
		out := map[[2]string]float64{}
		// O-46573：simdrill 演习仓腿排除——演习单元 open→closed<1s 窗内以
		// 真 venue 键+造数 px 的 filled 腿入偏移集产幻影差（esc#46545
		// recon 拍 mtm −43,420→brief 拍 −3,569,059 同键异值实证）。
		// LEFT JOIN 保 strategy_ref NULL 仓（手工/外仓）不误杀；
		// template_ref NOT LIKE 'simdrill%' 同 postmortem/hunger_esc/
		// venue_pos_beat 三先例谓词。
		rows, err := pool.Query(ctx, `SELECT l.venue,l.inst_id,l.side,l.sz,l.sz_unit,l.qty_base,
			COALESCE(l.cl_ord_id,'')
			FROM fin_order_leg l JOIN fin_position p ON p.execution_id=l.execution_id
			LEFT JOIN fin_strategy s ON s.id=p.strategy_ref
			WHERE p.state<>'closed' AND l.state='filled'
			  AND (s.template_ref IS NULL OR s.template_ref NOT LIKE 'simdrill%')`)
		if err != nil {
			return nil, err
		}
		type legRow struct {
			venue, inst, side, clOrdID string
			sz                         float64
			su                         *string
			qb                         *float64
		}
		var legs []legRow
		for rows.Next() {
			var lr legRow
			if err := rows.Scan(&lr.venue, &lr.inst, &lr.side, &lr.sz, &lr.su, &lr.qb, &lr.clOrdID); err != nil {
				continue
			}
			legs = append(legs, lr)
		}
		rows.Close()
		// O-70640：bill 原生币腿已入账覆盖集（懒取——无非 SWAP 腿候选
		// 本拍免全表扫）——spotNative 对每币 bill 无条件落 cashflow
		// （O 自执行单不判别——计价币侧 spotQuote 才有 clOrdId 去重径），
		// open 仓 mtm 镜像再叠 qty_base=同币量双计幻影（exec1739
		// OKB-USDT 0.319254→0.638508 实证，仓平 mtm 归零差自愈）。
		// 判别键=bill.raw clOrdId↔leg.cl_ord_id（spotQuote 同式先例），
		// 键含 ccy——计价币 cashflow 不误标基币覆盖。bill 未落地窗内
		// 无覆盖行=mtm 照计单账不错账；bill 落地自动让位=无缝切换。
		// raw='{}' 前史 bill 无 clOrdId 键=查不到覆盖=照计（漏判向
		// 非双计向）。
		needCov := false
		for _, lr := range legs {
			if lr.clOrdID != "" && !strings.HasSuffix(lr.inst, "-SWAP") &&
				len(strings.SplitN(lr.inst, "-", 2)) == 2 {
				needCov = true
				break
			}
		}
		covered := map[[2]string]bool{}
		if needCov {
			crows, err := pool.Query(ctx, `SELECT DISTINCT vb.raw->>'clOrdId', vb.ccy
				FROM fin_venue_bill vb
				JOIN fin_cashflow cf ON cf.source_table='fin_venue_bill'
					AND cf.source_ref=vb.id
				WHERE vb.raw->>'clOrdId'<>''`)
			if err != nil {
				return nil, err
			}
			for crows.Next() {
				var cid, ccy string
				if crows.Scan(&cid, &ccy) == nil {
					covered[[2]string{cid, ccy}] = true
				}
			}
			crows.Close()
		}
		for _, lr := range legs {
			venue, inst, side, clOrdID := lr.venue, lr.inst, lr.side, lr.clOrdID
			sz := lr.sz
			qtyBase, szUnit := 0.0, ""
			if lr.qb != nil {
				qtyBase = *lr.qb
			}
			if lr.su != nil {
				szUnit = *lr.su
			}
			sign := 1.0
			if side == "sell" {
				sign = -1.0
			}
			if strings.HasSuffix(inst, "-SWAP") {
				continue // 合约腿零现金偏移——upl 两侧同不入（工单#58664）
			}
			// O-34287 验收③：非合约腿偏移=基币原量入基币键（qty_base
			// 本币量不折 USDT——venue 基币余额/ledger 原币腿同径币量
			// 对拍；币量径无价依赖，USD 估值只进估值层不喂对账）。
			// inst BASE-QUOTE 双段解不出=跳过不产假偏移。
			parts := strings.SplitN(inst, "-", 2)
			if len(parts) != 2 {
				continue
			}
			// O-70640：bill 原生币腿已入账=币量已在 cashflow——mtm 镜像
			// 让位防双计（判别键 clOrdId+基币 ccy；bill 未到窗内照计）。
			if clOrdID != "" && covered[[2]string{clOrdID, parts[0]}] {
				continue
			}
			switch {
			case qtyBase > 0:
				out[[2]string{venue, parts[0]}] += sign * qtyBase
			case szUnit == "base":
				out[[2]string{venue, parts[0]}] += sign * sz
			}
		}
		return out, nil
	}
}
