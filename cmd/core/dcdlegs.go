// dcdlegs.go —— dcd 簿记机械环写件（O-33362——凭据+counted 现金腿同事务
// 配对；自 dcdrecon.go 拆出守 300 行棘轮）。全幂等：ordId 凭据在册即
// 整组跳过（调用侧前置检查+fin_0233 唯一索引双闸），腿/凭据同生同灭。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger"
	"o/internal/trading/okxexec"
)

// dcdCashCcy counted 腿币种闸（O-34287：原生币域开闸——BTC 回款/申购
// 按本币记账，凭据配对语义不变；形闸=ledger.CcyOK 同判）。
func dcdCashCcy(ccy string) bool { return ledger.CcyOK("okx", ccy) }

// dcdOccurTS venue ms 串→occurred_at（订阅锚 cTime/实结锚 settledTime
// 优先、settleTime 兜底；缺位=now()—— occurred_at NOT NULL 闭集）。
func dcdOccurTS(ms ...string) time.Time {
	for _, s := range ms {
		if v := okxexec.ParseF(s); v > 0 {
			return time.UnixMilli(int64(v)).UTC()
		}
	}
	return time.Now().UTC()
}

// dcdCashPost counted 现金腿入账（source_ref=配对凭据行——venue 订单即
// 归因源，凭据=簿记环书面凭据；禁推断记账律下来源行实存）。
// 工单#68901：现金腿显式归 okx:funding——申购扣款/结算回款/息的真实落账
// 户=资金来源户；okx:dcd 户只持 dcd_baseline 锁仓资产分量，不再吃现金腿
// （asset/bills type160-163 同源留档不重复产腿，防双计）。
// O-71170：posRef=确证仓位 id（0=未归因 NULL——position_ref 是仓级
// PnL 归因 JOIN 键，famedge/host_face/pnl_attr/strategy_pnl/hunger_esc
// 五消费面同键）。
func dcdCashPost(ctx context.Context, tx pgx.Tx, kind, ccy string, amt float64,
	credID, posRef int64, occurred time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,source_ref,source_table,occurred_at,account_id,position_ref)
		VALUES($1,'okx',$2,$3,$4,'fin_risk_decision',$5,'okx:funding',NULLIF($6,0))`,
		kind, ccy, amt, credID, occurred, posRef)
	return err
}

// dcdPosRef 现金腿仓位归因（O-71170）——两段确证链：
// ① venue_ord_id→fin_execution→fin_position 精确键（唯一命中即归因——
// ordId 是 venue 订单唯一键，仓已平仓照归因：结算腿写于仓收敛后
// state='closed' 仍须挂原仓，fin_position_fsm_trg 实证）；
// ② ordId 链零配退 productId 唯一非终态仓模糊配（state<>'closed' 域，
// 与 dcdSettleOne 同语义）；任一段多配=歧义返回 audit 说明
// fail-closed（posID=0 不猜仓，调用侧同事务落审计行）。
// 历史腿 position_ref=NULL 不回写（append-only 禁 UPDATE）——读面经
// source_ref→ordId→exec→position 链可溯（evladder_dcd 同径）。
func dcdPosRef(ctx context.Context, pool *pgxpool.Pool, ordID, productID string) (posID int64, audit string, err error) {
	var n int
	err = pool.QueryRow(ctx, `SELECT count(*) FROM fin_position p
		JOIN fin_execution e ON e.id=p.execution_id
		WHERE e.venue_ord_id=$1`, ordID).Scan(&n)
	if err != nil {
		return 0, "", err
	}
	switch {
	case n == 1:
		err = pool.QueryRow(ctx, `SELECT p.id FROM fin_position p
			JOIN fin_execution e ON e.id=p.execution_id
			WHERE e.venue_ord_id=$1`, ordID).Scan(&posID)
		return posID, "", err
	case n > 1:
		return 0, fmt.Sprintf("ordId链多配 n=%d", n), nil
	}
	err = pool.QueryRow(ctx, `SELECT count(*) FROM fin_position p
		JOIN fin_execution e ON e.id=p.execution_id
		WHERE (e.venue_ord_id IS NULL OR e.venue_ord_id='')
		  AND p.inst_id=$1 AND p.state<>'closed'`,
		productID).Scan(&n)
	if err != nil {
		return 0, "", err
	}
	if n > 1 {
		return 0, fmt.Sprintf("productId歧义 n=%d", n), nil
	}
	if n == 1 {
		err = pool.QueryRow(ctx, `SELECT p.id FROM fin_position p
			JOIN fin_execution e ON e.id=p.execution_id
			WHERE (e.venue_ord_id IS NULL OR e.venue_ord_id='')
			  AND p.inst_id=$1 AND p.state<>'closed'`,
			productID).Scan(&posID)
	}
	return posID, "", err
}

// dcdAttrAudit 歧义归因审计行（O-71170 fail-closed 留痕——与凭据/腿
// 同事务原子落，ops_event append-only 只插不改）。
func dcdAttrAudit(ctx context.Context, tx pgx.Tx, od okxexec.DcdOrder, audit string) error {
	_, err := tx.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
		VALUES('探测席','升件','',$1,'dcd_cash_attr_ambig',$2)`,
		fmt.Sprintf("dcd 现金腿仓位归因歧义 fail-closed 不猜仓：ordId=%s productId=%s——%s",
			od.OrdID, od.ProductID, audit), od.OrdID)
	return err
}

// dcdBaselineWrite 基线凭据+申购 counted 腿同事务（T-0101 凭据配对模型
// 机械化——形同 id=165/35358 业主手工凭据：decision=allow/reason=transfer/
// kind=open；腿 kind=dcd_out 负额=资金来源户扣款，dcd 户持基线锁仓资产）。
func dcdBaselineWrite(ctx context.Context, pool *pgxpool.Pool, od okxexec.DcdOrder) error {
	posRef, audit, err := dcdPosRef(ctx, pool, od.OrdID, od.ProductID)
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	intent, _ := json.Marshal(map[string]any{
		"op": "dcd_baseline", "kind": "transfer", "venue": "okx",
		"ccy": od.NotionalCcy, "amt": okxexec.ParseF(od.NotionalSz),
		"ordId": od.OrdID, "productId": od.ProductID})
	var credID int64
	if err := tx.QueryRow(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen,kind)
		VALUES($1,'allow','transfer',1,'open') RETURNING id`, intent).Scan(&credID); err != nil {
		return err
	}
	if audit != "" {
		if err := dcdAttrAudit(ctx, tx, od, audit); err != nil {
			return err
		}
	}
	if amt := okxexec.ParseF(od.NotionalSz); dcdCashCcy(od.NotionalCcy) && amt != 0 {
		if err := dcdCashPost(ctx, tx, "dcd_out", od.NotionalCcy, -amt, credID, posRef,
			dcdOccurTS(od.CTime)); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// dcdSettleWrite 结算凭据+counted 回款腿同事务（形同 id=35308 业主凭据
// +#33341 手工腿机械化；工单#68901 起现金腿归 okx:funding 真实回账户）。
// 腿拆分：yieldCcy=settleCcy∧0<yieldSz<settleSz
// →本金腿 dcd_in(+) +息腿 interest(+)（息=income 真赚域）；不可分拆
// →全额 dcd_in 实收（本金+息一体合法——现金域实收为准）。
// settleCcz∉本位闭集=无 counted 腿（杂币回款结构性不入账，凭据照落）。
func dcdSettleWrite(ctx context.Context, pool *pgxpool.Pool, od okxexec.DcdOrder) error {
	posRef, audit, err := dcdPosRef(ctx, pool, od.OrdID, od.ProductID)
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	intent, _ := json.Marshal(map[string]any{
		"op": "dcd_settle", "kind": "transfer", "venue": "okx",
		"ccy": od.SettleCcy, "amt": okxexec.ParseF(od.SettleSz),
		"ordId": od.OrdID, "productId": od.ProductID,
		"settlePx": od.SettlePx, "settleTime": od.SettleTime})
	var credID int64
	if err := tx.QueryRow(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen,kind)
		VALUES($1,'allow','transfer',1,'open') RETURNING id`, intent).Scan(&credID); err != nil {
		return err
	}
	if audit != "" {
		if err := dcdAttrAudit(ctx, tx, od, audit); err != nil {
			return err
		}
	}
	settleSz := okxexec.ParseF(od.SettleSz)
	if !dcdCashCcy(od.SettleCcy) || settleSz == 0 {
		return tx.Commit(ctx)
	}
	occurred := dcdOccurTS(od.SettledTime, od.SettleTime)
	yieldSz := okxexec.ParseF(od.YieldSz)
	if od.YieldCcy == od.SettleCcy && yieldSz > 0 && yieldSz < settleSz {
		if err := dcdCashPost(ctx, tx, "dcd_in", od.SettleCcy, settleSz-yieldSz,
			credID, posRef, occurred); err != nil {
			return err
		}
		if err := dcdCashPost(ctx, tx, "interest", od.SettleCcy, yieldSz,
			credID, posRef, occurred); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if err := dcdCashPost(ctx, tx, "dcd_in", od.SettleCcy, settleSz,
		credID, posRef, occurred); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
