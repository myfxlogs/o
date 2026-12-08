// realizedbook.go —— O-56150 平仓 realized 原子簿记核（deal 级幂等键=
// deal TicketNumber；流径 OnOrderUpdate 与轮询径 OrderHistory 内嵌 deal
// 共享同键——先至者落账、后来者精确闸吞，序无关双保险）。
// 从 tradebook.go 拆出（check-lines 300 棘轮——簿记核自成一文件）。
package mt5

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	mt5pb "o/internal/gen/mtapi/mt5"
)

// realizedDeal 平仓原子簿记单元（O-56150）——流径 OnOrderUpdate 与轮询径
// OrderHistory 内嵌 deal 共享同一幂等键=deal TicketNumber：
//
//	仓 ticket 是仓级聚合键——partial close 多段 realized 同仓 ticket 撞键
//	必丢段；deal ticket 逐段唯一=天然原子键，且流/轮询双径同载荷均可得
//	（流帧 Deal.TicketNumber ↔ 行嵌 DealInternalOut/PartialCloseDeals
//	.TicketNumber）。双径同键=先至者落账、后来者被精确闸吞，序无关。
type realizedDeal struct {
	dealTicket int64
	posTicket  int64 // legacy 桥键（本票根修前轮询以仓票为键）+position_ref 归仓索
	symbol     string
	comment    string // 开仓 comment（O 单 clOrdID 关联——平仓 deal comment 常空，调用方回填行/帧 Order 域）
	amount     float64
	occurred   time.Time
}

// dealRealized deal 级 realized 聚合（Profit 价差+Swap+Commission+Fee——
// venue balance 增量全分量，与行级聚合式同构但粒度=原子 deal）。
func dealRealized(d *mt5pb.DealInternal) float64 {
	return d.GetProfit() + d.GetSwap() + d.GetCommission() + d.GetFee()
}

// tradeEmbeddedDeals OrderHistory 行内嵌 deal 全谱提取——DealInternalIn
// （开仓段：佣金户 open 当拍扣佣=balance 守恒分量，零佣户额零天然跳）
// +PartialCloseDeals（部分平段）+DealInternalOut（全平末段）合谱按票号
// 去重。deal 自携分量即 venue balance 增量（MT5 语义：balance 随 deal
// 逐笔变动非随仓——分量带号域在 deal 体），direction 不分皆守恒相关。
func tradeEmbeddedDeals(o *mt5pb.Order) []*mt5pb.DealInternal {
	var all []*mt5pb.DealInternal
	if d := o.GetDealInternalIn(); d != nil {
		all = append(all, d)
	}
	all = append(all, o.GetPartialCloseDeals()...)
	if d := o.GetDealInternalOut(); d != nil {
		all = append(all, d)
	}
	var out []*mt5pb.DealInternal
	seen := map[int64]bool{}
	for _, d := range all {
		if d == nil || !isTradeDeal(d.GetType()) {
			continue
		}
		if seen[d.GetTicketNumber()] {
			continue
		}
		seen[d.GetTicketNumber()] = true
		out = append(out, d)
	}
	return out
}

// dealPosTicket 仓键解析——deal 载 PositionTicket 优先（XMR 实证域在），
// 缺=行票（OrderHistory 行=每仓一行 posTicket 域实证形）。
func dealPosTicket(d *mt5pb.DealInternal, o *mt5pb.Order) int64 {
	if t := d.GetPositionTicket(); t != 0 {
		return t
	}
	return o.GetTicket()
}

// dealOutTime deal 执行时刻——OpenTimeAsDateTime 优先，OpenTimeMs 毫秒
// 回落，全缺=调用方兜底（轮询=行时刻；流=帧到时刻近似——event 当拍
// 秒级差无害，occurred 容差窗 72h 吸收）。
func dealOutTime(d *mt5pb.DealInternal, fallback time.Time) time.Time {
	if ts := d.GetOpenTimeAsDateTime(); ts != nil {
		if t := ts.AsTime(); !t.IsZero() {
			return t.UTC()
		}
	}
	if ms := d.GetOpenTimeMs(); ms > 0 {
		return time.UnixMilli(ms).UTC()
	}
	return fallback
}

func orFirst(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}

// bookRealizedDeal realized→fin_cashflow kind='trade_pnl' 共享簿记核
// （O-56150——流/轮询双径同一写径）。幂等三闸：
//
//	①精确重放闸——source_ref=deal TicketNumber（mt5_deal_uk 硬约束+
//	  WHERE NOT EXISTS 预检双保险，流/轮询序无关先至者胜）；
//	②legacy 桥——本票根修前轮询以仓票为键的存量行（如 #12388
//	  source_ref=1672082480）：仓票键已簿=守恒已足，任何额皆不重簿
//	  （票号单调域仓票/ deal 票不互撞）；
//	③人工先例容差闸——非 mt5_deal 行同号金额容差窗内=人工已簿
//	  （recon_adjust#12146 域）不双记。
//
// position_ref 归仓双索：comment=clOrdID 命中 fin_order_leg（开仓 comment
// 域）；平仓 deal comment 常空——venue_ticket=仓票回落（execution 写径
// 钉 venue_ticket=MT5 仓凭据，close 回包链同键）。手动仓=NULL 豁免同前。
func (c *Collector) bookRealizedDeal(ctx context.Context, a *acctRun, d realizedDeal, acctID string) {
	posRef := c.positionRefFor(ctx, a, d.comment, d.posTicket)
	var id int64
	err := c.pool.QueryRow(ctx, `INSERT INTO fin_cashflow(kind,venue,ccy,amount,position_ref,source_ref,source_table,occurred_at,account_id)
		SELECT 'trade_pnl',$5,'USD',$1,$2,$3::bigint,'mt5_deal',$4,NULLIF($6,'')
		WHERE NOT EXISTS (
			SELECT 1 FROM fin_cashflow f
			WHERE f.account_id=$6 AND f.source_table='mt5_deal' AND f.source_ref=$3::bigint)
		AND NOT EXISTS (
			SELECT 1 FROM fin_cashflow f
			WHERE $7::bigint<>0 AND f.account_id=$6 AND f.source_table='mt5_deal' AND f.source_ref=$7::bigint)
		AND NOT EXISTS (
			SELECT 1 FROM fin_cashflow f
			WHERE f.account_id=$6 AND f.source_table<>'mt5_deal'
			  AND f.amount*$1 > 0
			  AND abs(abs(f.amount)-abs($1)) <= greatest($8, abs($1)*0.002)
			  AND abs(extract(epoch from (f.occurred_at - $4))) <= $9)
		RETURNING id`,
		d.amount, posRef, d.dealTicket, d.occurred,
		a.acct.Venue, acctID, d.posTicket, manualAmtAbsTol, manualMatchWindowSec).Scan(&id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		c.classifyDealSkip(ctx, a, d, acctID) // 幂等跳过非写败——不计拒因
		return
	case err != nil:
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			c.classifyDealSkip(ctx, a, d, acctID) // 唯一索引兜底命中——并发/重放竞态按重放收
			return
		}
		c.rej.Inc("write_err")
		log.Printf("[mt5] %s 平仓入账写败 deal=%d pos=%d amt=%.4f: %v", a.acct.Venue, d.dealTicket, d.posTicket, d.amount, err)
		return
	}
	log.Printf("[mt5] %s 平仓入账 id=%d amt=%.4f deal=%d pos=%d sym=%s occurred=%s lag=%.0fs comment=%q",
		a.acct.Venue, id, d.amount, d.dealTicket, d.posTicket, d.symbol, d.occurred.Format(time.RFC3339),
		time.Since(d.occurred).Seconds(), d.comment)
}

// positionRefFor O 仓归仓双索——①comment=clOrdID→leg→position（开仓
// comment 钉 clOrdID 写径）；②venue_ticket=仓票→leg→position（平仓 deal
// comment 空域回落——execution venue_ticket=MT5 仓凭据同键）。手动/外部
// 仓两索皆空=NULL（聚合层豁免天然）。
func (c *Collector) positionRefFor(ctx context.Context, a *acctRun, comment string, posTicket int64) *int64 {
	if comment != "" && c.ownOrder(ctx, comment) {
		var pid int64
		if err := c.pool.QueryRow(ctx,
			`SELECT p.id FROM fin_order_leg l JOIN fin_position p ON p.execution_id=l.execution_id
			 WHERE l.cl_ord_id=$1 ORDER BY p.id DESC LIMIT 1`, comment).Scan(&pid); err == nil {
			return &pid
		}
	}
	if posTicket != 0 {
		var pid int64
		if err := c.pool.QueryRow(ctx,
			`SELECT p.id FROM fin_order_leg l JOIN fin_position p ON p.execution_id=l.execution_id
			 WHERE l.venue_ticket=$1 AND l.venue=$2 ORDER BY p.id DESC LIMIT 1`,
			posTicket, a.acct.Venue).Scan(&pid); err == nil {
			return &pid
		}
	}
	return nil
}

// classifyDealSkip 幂等跳过归因——精确重放（deal 键行已在）静默 vs
// legacy 桥/人工先例命中注记（判词可追，非写败不计拒因）。
func (c *Collector) classifyDealSkip(ctx context.Context, a *acctRun, d realizedDeal, acctID string) {
	var exact bool
	_ = c.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM fin_cashflow WHERE account_id=$1
		 AND source_table='mt5_deal' AND source_ref=$2)`, acctID, d.dealTicket).Scan(&exact)
	if exact {
		return // 精确重放——静默幂等（流/轮询双到+重叠窗常态）
	}
	log.Printf("[mt5] %s 平仓行已簿跳 deal=%d pos=%d amt=%.4f（legacy桥/人工先例在先——不双记）",
		a.acct.Venue, d.dealTicket, d.posTicket, d.amount)
}
