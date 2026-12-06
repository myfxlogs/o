// orderupd_test.go —— O-56150 平仓 realized 当拍簿记回归桩测：
// ①OrderHistory 缺交易行场景（票面实证前提——流径独立覆盖）；
// ②流/轮询双径同幂等键序无关不双记；③partial close 逐段原子簿记；
// ④legacy 仓票键桥不重簿；⑤人工 recon_adjust 先例容差抑制；
// ⑥开仓向/余额型 deal 非簿记域；⑦venue_ticket 归仓索。
package mt5

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
	mt5pb "o/internal/gen/mtapi/mt5"
)

// streamCloseSummary 流帧桩——平仓事件（XMR probe 实证形：posTicket=
// 仓票、out deal 独立票、profit 载 deal 体）。
func streamCloseSummary(posTicket, dealTicket int64, profit float64, close time.Time) *mt5pb.OrderUpdateSummary {
	return &mt5pb.OrderUpdateSummary{
		Update: &mt5pb.OrderUpdate{
			Type: mt5pb.UpdateType_UpdateType_MarketClose,
			Deal: &mt5pb.DealInternal{
				TicketNumber:       dealTicket,
				PositionTicket:     posTicket,
				Type:               mt5pb.DealType_DealType_DealSell,
				Direction:          mt5pb.Direction_Direction_Out,
				Symbol:             "GOLD",
				Profit:             profit,
				OpenTimeAsDateTime: timestamppb.New(close),
				OpenTimeMs:         close.UnixMilli(),
			},
			Order: &mt5pb.Order{Ticket: posTicket, Symbol: "GOLD"},
		},
	}
}

func dealCount(t *testing.T, c *Collector, dealTicket int64) int {
	t.Helper()
	var n int
	if err := c.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM fin_cashflow WHERE source_table='mt5_deal' AND source_ref=$1`,
		dealTicket).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestStreamCloseWithoutHistoryRow 票面核心回归——OrderHistory 缺交易行
// 场景：无任何行级事实，流帧平仓 deal 独立落 trade_pnl（键=deal 票
// 1731297399 非仓票——XMR probe 票域实录形）。
func TestStreamCloseWithoutHistoryRow(t *testing.T) {
	c := newBalanceCollector(t)
	ctx := context.Background()
	close := time.Date(2026, 12, 2, 5, 18, 0, 0, time.UTC)
	c.bookOrderUpdate(ctx, testAcct(), streamCloseSummary(1671755402, 1731297399, 39.44, close))
	if n := dealCount(t, c, 1731297399); n != 1 {
		t.Fatalf("流径平仓未落账 n=%d want 1（OrderHistory 缺行场景守恒缺口）", n)
	}
	var amt float64
	var kind string
	if err := c.pool.QueryRow(ctx,
		`SELECT amount,kind FROM fin_cashflow WHERE source_table='mt5_deal' AND source_ref=1731297399`).
		Scan(&amt, &kind); err != nil {
		t.Fatal(err)
	}
	if amt != 39.44 || kind != "trade_pnl" {
		t.Fatalf("行域错 amt=%v kind=%s want 39.44/trade_pnl", amt, kind)
	}
}

// TestStreamThenPollNoDouble 流先至→轮询重扫同 deal——精确闸吞不双记。
func TestStreamThenPollNoDouble(t *testing.T) {
	c := newBalanceCollector(t)
	ctx := context.Background()
	close := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	c.bookOrderUpdate(ctx, testAcct(), streamCloseSummary(1671755402, 1731297399, 39.44, close))
	// 轮询径后至——OrderHistory 行内嵌同一 out deal（XMR 实证形）
	o := tradeOrder(1671755402, "", 39.44, close)
	o.DealInternalOut = &mt5pb.DealInternal{
		TicketNumber:   1731297399,
		PositionTicket: 1671755402,
		Type:           mt5pb.DealType_DealType_DealSell,
		Direction:      mt5pb.Direction_Direction_Out,
		Profit:         39.44,
		OpenTimeMs:     close.UnixMilli(),
	}
	c.balanceDeal(ctx, testAcct(), o)
	if n := dealCount(t, c, 1731297399); n != 1 {
		t.Fatalf("流+轮询双到后行数=%d want 1（同键幂等失效）", n)
	}
}

// TestPollThenStreamNoDouble 轮询先至→流帧重放/迟到——序无关同键不双记。
func TestPollThenStreamNoDouble(t *testing.T) {
	c := newBalanceCollector(t)
	ctx := context.Background()
	close := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	o := tradeOrder(1671755402, "", 39.44, close)
	o.DealInternalOut = &mt5pb.DealInternal{
		TicketNumber:   1731297399,
		PositionTicket: 1671755402,
		Type:           mt5pb.DealType_DealType_DealSell,
		Direction:      mt5pb.Direction_Direction_Out,
		Profit:         39.44,
		OpenTimeMs:     close.UnixMilli(),
	}
	c.balanceDeal(ctx, testAcct(), o)
	c.bookOrderUpdate(ctx, testAcct(), streamCloseSummary(1671755402, 1731297399, 39.44, close))
	if n := dealCount(t, c, 1731297399); n != 1 {
		t.Fatalf("轮询+流双到后行数=%d want 1（序无关幂等失效）", n)
	}
}

// TestPartialCloseAtomicSegments partial close 多段 realized——同仓票
// 三 deal 各段原子入账（仓票键必丢段=deal 票键选型判据实证）。
func TestPartialCloseAtomicSegments(t *testing.T) {
	c := newBalanceCollector(t)
	ctx := context.Background()
	close := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	o := tradeOrder(1671755402, "", 30.0, close)
	mkDeal := func(ticket int64, profit float64) *mt5pb.DealInternal {
		return &mt5pb.DealInternal{
			TicketNumber:   ticket,
			PositionTicket: 1671755402,
			Type:           mt5pb.DealType_DealType_DealSell,
			Direction:      mt5pb.Direction_Direction_Out,
			Profit:         profit,
			OpenTimeMs:     close.UnixMilli(),
		}
	}
	o.PartialCloseDeals = []*mt5pb.DealInternal{mkDeal(1731297301, 10.0), mkDeal(1731297302, 12.0)}
	o.DealInternalOut = mkDeal(1731297399, 8.0)
	c.balanceDeal(ctx, testAcct(), o)
	for _, tk := range []int64{1731297301, 1731297302, 1731297399} {
		if n := dealCount(t, c, tk); n != 1 {
			t.Fatalf("partial 段 deal=%d 行数=%d want 1（逐段原子簿记缺口）", tk, n)
		}
	}
	// 重放整行——三段皆幂等无新增
	c.balanceDeal(ctx, testAcct(), o)
	var total int
	if err := c.pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_cashflow WHERE source_table='mt5_deal' AND kind='trade_pnl'`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 3 {
		t.Fatalf("重放后总行数=%d want 3", total)
	}
}

// TestLegacyPositionKeyBridge legacy 仓票键存量行桥——根修前轮询形
// （source_ref=仓票）已簿则 deal 粒度新键不重簿（生产 #12388 域实证：
// source_ref=1672082480 仓票键行已在，重扫禁双记）。
func TestLegacyPositionKeyBridge(t *testing.T) {
	c := newBalanceCollector(t)
	ctx := context.Background()
	close := time.Now().UTC().Truncate(time.Second).Add(-48 * time.Hour)
	acctID := "exness:3001157"
	// legacy 行直插——根修前轮询键形（仓票 1672082480 为 source_ref）
	if _, err := c.pool.Exec(ctx, `INSERT INTO fin_cashflow(kind,venue,ccy,amount,source_ref,source_table,occurred_at,account_id)
		VALUES('trade_pnl','exness','USD',-0.86,1672082480,'mt5_deal',$1,$2)`,
		close, acctID); err != nil {
		t.Fatal(err)
	}
	// 新轮询径重扫——内嵌 deal 键 1731497461 应被 legacy 桥吞
	o := tradeOrder(1672082480, "", -0.86, close)
	o.DealInternalOut = &mt5pb.DealInternal{
		TicketNumber:   1731497461,
		PositionTicket: 1672082480,
		Type:           mt5pb.DealType_DealType_DealSell,
		Direction:      mt5pb.Direction_Direction_Out,
		Profit:         -0.86,
		OpenTimeMs:     close.UnixMilli(),
	}
	c.balanceDeal(ctx, testAcct(), o)
	if n := dealCount(t, c, 1731497461); n != 0 {
		t.Fatalf("legacy 桥失效——deal 键新行 n=%d（双记毒账）", n)
	}
	// 流径同帧亦被桥吞
	c.bookOrderUpdate(ctx, testAcct(), streamCloseSummary(1672082480, 1731497461, -0.86, close))
	var total int
	if err := c.pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_cashflow WHERE source_table='mt5_deal'`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 1 {
		t.Fatalf("双径扫后总行数=%d want 1（legacy 桥序无关性破）", total)
	}
}

// TestManualReconAdjustSuppresses 人工 recon_adjust 先例容差抑制——
// 票面 #12146 域：非 mt5_deal 人工行同额窗内=已簿不双记。
func TestManualReconAdjustSuppresses(t *testing.T) {
	c := newBalanceCollector(t)
	ctx := context.Background()
	close := time.Now().UTC().Truncate(time.Second).Add(-20 * time.Hour)
	if _, err := c.pool.Exec(ctx, `INSERT INTO fin_cashflow(kind,venue,ccy,amount,source_ref,source_table,occurred_at,account_id)
		VALUES('recon_adjust','exness','USD',39.44,12146,'ops_event',$1,'exness:3001157')`,
		close.Add(12*time.Hour)); err != nil { // 人工簿记 occurred 滞后 12h——72h 窗内
		t.Fatal(err)
	}
	c.bookOrderUpdate(ctx, testAcct(), streamCloseSummary(1671755402, 1731297399, 39.44, close))
	if n := dealCount(t, c, 1731297399); n != 0 {
		t.Fatalf("人工先例抑制失效——canonical 行 n=%d（与 recon_adjust 双记毒账）", n)
	}
}

// TestStreamIgnoresNonCloseDeals 开仓向/余额型 deal 非簿记域——
// direction=In 开仓 deal、DealType_Balance 充提 deal 皆不触 trade_pnl。
func TestStreamIgnoresNonCloseDeals(t *testing.T) {
	c := newBalanceCollector(t)
	ctx := context.Background()
	close := time.Now().UTC().Truncate(time.Second)
	open := &mt5pb.OrderUpdateSummary{Update: &mt5pb.OrderUpdate{
		Type: mt5pb.UpdateType_UpdateType_MarketOpen,
		Deal: &mt5pb.DealInternal{
			TicketNumber:   1731159838,
			PositionTicket: 1671755402,
			Type:           mt5pb.DealType_DealType_DealBuy,
			Direction:      mt5pb.Direction_Direction_In,
			Profit:         0,
			OpenTimeMs:     close.UnixMilli(),
		},
	}}
	c.bookOrderUpdate(ctx, testAcct(), open)
	bal := &mt5pb.OrderUpdateSummary{Update: &mt5pb.OrderUpdate{
		Type: mt5pb.UpdateType_UpdateType_Balance,
		Deal: &mt5pb.DealInternal{
			TicketNumber: 1716105336,
			Type:         mt5pb.DealType_DealType_Balance,
			Direction:    mt5pb.Direction_Direction_In,
			Profit:       1000,
			OpenTimeMs:   close.UnixMilli(),
		},
	}}
	c.bookOrderUpdate(ctx, testAcct(), bal)
	var total int
	if err := c.pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_cashflow WHERE source_table='mt5_deal'`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 0 {
		t.Fatalf("非平仓域误簿记 total=%d want 0", total)
	}
}

// TestVenueTicketPositionRef 平仓 deal comment 空域归仓索——venue_ticket
// =仓票命中 fin_order_leg 则 position_ref 归仓（O 单 close 回包 comment
// 常空实证形的归仓不断链锚）。
func TestVenueTicketPositionRef(t *testing.T) {
	c := newBalanceCollector(t)
	ctx := context.Background()
	var eid int64
	if err := c.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(inst_id,notional_usd,state) VALUES('GOLD',100,'open') RETURNING id`).
		Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if _, err := c.pool.Exec(ctx,
		`INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,ord_type,venue_ticket)
		 VALUES($1,1,'ph-xmr-g1-abc','exness','buy','GOLD',0.1,'filled','market',1671755402)`, eid); err != nil {
		t.Fatal(err)
	}
	var pid int64
	if err := c.pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,inst_id,notional_usd,state) VALUES($1,'GOLD',100,'open') RETURNING id`,
		eid).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	// 流帧 deal comment 空、Order comment 亦空——venue_ticket 索独撑
	c.bookOrderUpdate(ctx, testAcct(), streamCloseSummary(1671755402, 1731297399, 39.44,
		time.Now().UTC().Truncate(time.Second)))
	var pref *int64
	if err := c.pool.QueryRow(ctx,
		`SELECT position_ref FROM fin_cashflow WHERE source_table='mt5_deal' AND source_ref=1731297399`).
		Scan(&pref); err != nil {
		t.Fatal(err)
	}
	if pref == nil || *pref != pid {
		t.Fatalf("venue_ticket 归仓断链 position_ref=%v want %d", pref, pid)
	}
}

// TestCloseByOppositeDealBooked close-by 对销双腿——Deal+OppositeDeal
// 各自实现各键入账（对销平仓双侧 realized 守恒锚）。
func TestCloseByOppositeDealBooked(t *testing.T) {
	c := newBalanceCollector(t)
	ctx := context.Background()
	close := time.Now().UTC().Truncate(time.Second)
	s := streamCloseSummary(1671755402, 1731297399, 20.0, close)
	s.Update.Type = mt5pb.UpdateType_UpdateType_MarketCloseBy
	s.Update.OppositeDeal = &mt5pb.DealInternal{
		TicketNumber:   1731297400,
		PositionTicket: 1671755410,
		Type:           mt5pb.DealType_DealType_DealBuy,
		Direction:      mt5pb.Direction_Direction_OutBy,
		Profit:         -14.0,
		OpenTimeMs:     close.UnixMilli(),
	}
	c.bookOrderUpdate(ctx, testAcct(), s)
	if n := dealCount(t, c, 1731297399); n != 1 {
		t.Fatalf("close-by 主腿未簿 n=%d", n)
	}
	if n := dealCount(t, c, 1731297400); n != 1 {
		t.Fatalf("close-by 对销腿未簿 n=%d（守恒缺口）", n)
	}
}
