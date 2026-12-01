// settle.go —— closed 仓结算岗（T-0419 自 run.go 拆件——行数棘轮）：
// 实现额=Σcashflow+裸袋挂账落 settled_*。
// O-53410 平仓净产蒸发根修：bill ingest 滞后拍（生产实证仓#190 平仓
// 后 27s 腿才落账），settled_at 一次闸把未齐净额永久冻结——多腿同刻
// 平仓的 trade_pnl/fee 腿全蒸发（+0.0000 假净）。判据三段：
//   - 平仓窗 grace=90s 内不结（迟腿常规域）；
//   - 仓腿 ts 静默窗同 90s——腿仍飞不结（backfill 补灌同闸）；
//   - 兜底时帽 1h——超帽腿仍飞亦结算（fail-visible WARN 非静默，
//     防 venue 极端滞后致仓永挂未结）。
package ledger

import (
	"context"
	"log"
)

// settleGraceDef/settleCapDef 结算延迟窗/兜底时帽缺省（O-53410——bill ingest 滞
// 后域 27s 实证×3 拍余量；帽防极端滞后永挂）。
const (
	settleGraceDef = "90 seconds"
	settleCapDef   = "1 hour"
)

// settle closed 未结算仓：实现额=Σcashflow+裸袋挂账（position_ref 过滤）落
// settled_*——T-0419 账实根修：平仓未回资产=bare_bag_usd 挂账非实现损
// （「closed 了但货还在」静默背离禁线；挂账 NULL=无袋按纯现金净）。
// O-53410：判据=cap∨(due∧quiet)——due=closed_at 陈过 grace，quiet=
// 仓腿 ts 静默过 grace；cap 强制结算时腿仍飞=WARN 显形（未齐净额
// 标疑非真账冻结）。
func (r *Runner) settle(ctx context.Context) error {
	rows, err := r.pool.Query(ctx, `SELECT id,COALESCE(bare_bag_usd,0),
		COALESCE(closed_at,'-infinity'::timestamptz) < now()-interval '`+r.settleGrace+`' AS due,
		EXISTS(SELECT 1 FROM fin_cashflow c WHERE c.position_ref=fin_position.id
			AND c.ts>now()-interval '`+r.settleGrace+`') AS legs_fresh,
		COALESCE(closed_at,'-infinity'::timestamptz) < now()-interval '`+r.settleCap+`' AS capped
		FROM fin_position
		WHERE state='closed' AND settled_at IS NULL`)
	if err != nil {
		return err
	}
	var ids []struct {
		id     int64
		bag    float64
		due    bool
		fresh  bool
		capped bool
	}
	for rows.Next() {
		var x struct {
			id     int64
			bag    float64
			due    bool
			fresh  bool
			capped bool
		}
		if err := rows.Scan(&x.id, &x.bag, &x.due, &x.fresh, &x.capped); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, x)
	}
	rows.Close()
	for _, x := range ids {
		switch {
		case x.capped:
			if x.fresh {
				log.Printf("WARN [ledger] 仓 #%d 兜底时帽强制结算——腿仍飞（迟腿或漏计，settled 标疑）", x.id)
			}
		case x.due && !x.fresh:
			// 静默达标——正常结算径
		default:
			continue // 平仓窗内/腿仍飞——下拍再判
		}
		var net float64
		if err := r.pool.QueryRow(ctx,
			"SELECT COALESCE(sum(amount),0) FROM fin_cashflow WHERE position_ref=$1 AND kind NOT IN ('earn_in','earn_out') AND ccy IN ('USDT','USD') ", x.id).Scan(&net); err != nil {
			return err
		}
		net += x.bag
		if _, err := r.pool.Exec(ctx,
			"UPDATE fin_position SET settled_amount=$2,settled_ccy='USDT',settled_at=now() WHERE id=$1", x.id, net); err != nil {
			r.rej.Inc("write_err")
			return err
		}
		if x.bag != 0 {
			log.Printf("[ledger] 仓 #%d 结算落位 net=%.4f USDT（含裸袋挂账 %.4f——未回资产非实现损）", x.id, net, x.bag)
		} else {
			log.Printf("[ledger] 仓 #%d 结算落位 net=%.4f USDT", x.id, net)
		}
		r.postmortem(ctx, x.id) // T-0420 结案判定机——settled 落位同槽每平必审
	}
	// 迟腿复算（O-53410 settled_at 非终态化）：已结算仓的 position_ref
	// 腿在 settled_at 后落地→净额重算覆盖，settled_at 随更——腿再迟
	// 亦自愈不蒸发；postmortem 不重审（案已结）。
	if err := r.resettleLateLegs(ctx); err != nil {
		return err
	}
	return nil
}

// resettleLateLegs settled 仓新簿 position_ref 腿触发净额复算——迟腿
// 不冻结（O-53410：cap 强结/backfill 后落地腿照样进净产）。
func (r *Runner) resettleLateLegs(ctx context.Context) error {
	rows, err := r.pool.Query(ctx, `SELECT p.id,COALESCE(p.bare_bag_usd,0)
		FROM fin_position p
		WHERE p.state='closed' AND p.settled_at IS NOT NULL
		  AND EXISTS(SELECT 1 FROM fin_cashflow c WHERE c.position_ref=p.id
			AND c.ts>p.settled_at)`)
	if err != nil {
		return err
	}
	var ids []struct {
		id  int64
		bag float64
	}
	for rows.Next() {
		var x struct {
			id  int64
			bag float64
		}
		if err := rows.Scan(&x.id, &x.bag); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, x)
	}
	rows.Close()
	for _, x := range ids {
		var net float64
		if err := r.pool.QueryRow(ctx,
			"SELECT COALESCE(sum(amount),0) FROM fin_cashflow WHERE position_ref=$1 AND kind NOT IN ('earn_in','earn_out') AND ccy IN ('USDT','USD') ", x.id).Scan(&net); err != nil {
			return err
		}
		net += x.bag
		if _, err := r.pool.Exec(ctx,
			"UPDATE fin_position SET settled_amount=$2,settled_at=now() WHERE id=$1", x.id, net); err != nil {
			r.rej.Inc("write_err")
			return err
		}
		log.Printf("[ledger] 仓 #%d 迟腿复算 net=%.4f USDT（settled_at 随更）", x.id, net)
	}
	return nil
}
