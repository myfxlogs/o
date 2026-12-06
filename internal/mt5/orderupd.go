// orderupd.go —— O-56150 平仓 realized 当拍簿记径（流径当拍+轮询兜底
// 同幂等键）：OnOrderUpdate 事件流→平仓向 deal→bookRealizedDeal（键=
// deal TicketNumber——与 OrderHistory 轮询径同键，先至者落账、后来者
// 精确闸吞，序无关双保险）。
// 票面三修法对位：①执行回包径=本流即 venue 回包级事件链（比执行侧
// 簿记覆盖更全——O 单/probe/手动平仓同径皆当拍，不限执行引擎经手）；
// ②③轮询兜底照旧（balanceOpsLoop per-deal 升级同键）。OrderHistory
// 缺交易行场景（票面实证前提）由本径独立覆盖——回归测试锚。
package mt5

import (
	"context"
	"fmt"
	"log"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	mt5pb "o/internal/gen/mtapi/mt5"
)

// orderUpdateLoop OnOrderUpdate 帧消费——事件型推送（开/平/部分平/止损
// 止盈触发；空仓静默=无事件非流死）。平仓向 deal 逐帧簿记；帧内嵌
// Error/空 Result/无 Update 帧跳过。返回 err=流死（调用侧判 Unimplemented
// 不杀会话，余皆会话退重连）。
func (c *Collector) orderUpdateLoop(ctx context.Context, st grpc.ServerStreamingClient[mt5pb.OnOrderUpdateReply], a *acctRun) error {
	for {
		f, err := st.Recv()
		if err != nil {
			return err
		}
		if f.Error != nil || f.Result == nil || f.Result.GetUpdate() == nil {
			continue
		}
		c.bookOrderUpdate(ctx, a, f.Result)
	}
}

// bookOrderUpdate 单帧处置——Update.Deal/OppositeDeal 平仓向（direction
// ∈Out/InOut/OutBy 且 DealBuy/DealSell 型）逐段簿记：
//
//	方向过滤=语义本真判据（平仓向 deal 即平仓实现，与 UpdateType 分型
//	解耦——MarketClose/PartialClose/OnStopLoss/OnTakeProfit/OnStopOut/
//	MarketCloseBy 乃至净额翻转 InOut 皆覆盖，无需分型枚举穷举）；
//	OppositeDeal=close-by 对销腿独立实现（键各自 deal 票不互撞）；
//	帧内同票去重防载荷复载双簿。
func (c *Collector) bookOrderUpdate(ctx context.Context, a *acctRun, r *mt5pb.OrderUpdateSummary) {
	upd := r.GetUpdate()
	ordComment := upd.GetOrder().GetComment()
	now := time.Now().UTC()
	seen := map[int64]bool{}
	for _, d := range []*mt5pb.DealInternal{upd.GetDeal(), upd.GetOppositeDeal()} {
		if d == nil || !isTradeDeal(d.GetType()) || d.GetDirection() == mt5pb.Direction_Direction_In {
			continue
		}
		if seen[d.GetTicketNumber()] {
			continue
		}
		seen[d.GetTicketNumber()] = true
		amt := dealRealized(d)
		if amt == 0 {
			continue // 零额段无守恒量——跳
		}
		acctID := c.acctIDFor(ctx, a)
		if acctID == "" {
			c.rej.Inc("write_err")
			log.Printf("[mt5] %s 流径平仓账户解析空跳 deal=%d（fin_account 册缺——注册表契约）", a.acct.Venue, d.GetTicketNumber())
			return
		}
		posTicket := d.GetPositionTicket()
		if posTicket == 0 {
			posTicket = upd.GetOrder().GetTicket() // 载荷缺仓票=帧内 Order 行票回落（仓票/行票同域实证形）
		}
		c.bookRealizedDeal(ctx, a, realizedDeal{
			dealTicket: d.GetTicketNumber(),
			posTicket:  posTicket,
			symbol:     orFirst(d.GetSymbol(), upd.GetOrder().GetSymbol()),
			comment:    orFirst(d.GetComment(), ordComment),
			amount:     amt,
			occurred:   dealOutTime(d, now),
		}, acctID)
	}
}

// SubscribeOrderUpdate 订单事件推送订阅（O-56150——平仓 deal 当拍簿记径
// 前置；回执 Result=在册仓全档同 SubscribeOrderProfit。败≠流死：不阻
// 塞会话，轮询兜底径独撑时仍守恒）。
func (c *Client) SubscribeOrderUpdate(ctx context.Context) error {
	uctx, cancel := c.CallCtx(ctx)
	defer cancel()
	r, err := c.subs.SubscribeOrderUpdate(uctx, &mt5pb.SubscribeOrderUpdateRequest{Id: c.token})
	if err != nil {
		return err
	}
	if r.Error != nil {
		return fmt.Errorf("subscribe order update: %s", r.Error.Message)
	}
	return nil
}

// OnOrderUpdate 订单事件推送流（O-56150——事件型推送：开/平/部分平/止损
// 止盈触发帧携 OrderUpdate{Deal,OppositeDeal,Order,Type}+全账户摘要；
// 空仓静默=无事件非流死。断线=err 返回由调用方重连）。
func (c *Client) OnOrderUpdate(ctx context.Context) (grpc.ServerStreamingClient[mt5pb.OnOrderUpdateReply], error) {
	return c.strm.OnOrderUpdate(c.authed(ctx), &mt5pb.OnOrderUpdateRequest{Id: c.token})
}

// startOrderUpdateStream O-56150 平仓 realized 当拍簿记径挂载——OnOrderUpdate
// 事件流（平仓向 deal 当拍落 trade_pnl，键=deal 票与轮询兜底同键序无关）。
// 流死=会话退重连同 profit 流例；Unimplemented=网关缺面——轮询兜底独撑
// 不杀会话（15min 拍距守恒仍全，当拍性降级有日志显形）。拆出自 session()
// （check-lines 300 棘轮——挂载逻辑自成一段）。
func (c *Collector) startOrderUpdateStream(ctx, sessCtx context.Context, cl *Client, a *acctRun,
	profitErr chan<- error, cancel context.CancelFunc) {
	// O-56150 平仓 realized 当拍簿记径——OnOrderUpdate 事件流（平仓向
	// deal 当拍落 trade_pnl，键=deal 票与轮询兜底同键序无关）。流死=
	// 会话退重连同 profit 流例；Unimplemented=网关缺面——轮询兜底独撑
	// 不杀会话（15min 拍距守恒仍全，当拍性降级有日志显形）。
	if err := cl.SubscribeOrderUpdate(ctx); err != nil {
		c.rej.Inc("subscribe_failed")
		log.Printf("[mt5] %s SubscribeOrderUpdate 败（轮询兜底独撑不阻塞）: %v", a.acct.Venue, err)
	}
	ustr, err := cl.OnOrderUpdate(sessCtx)
	if err != nil {
		log.Printf("WARN [mt5] %s OnOrderUpdate 开流败——平仓簿记走轮询兜底（当拍性降级）: %v", a.acct.Venue, err)
	} else {
		go func() {
			err := c.orderUpdateLoop(sessCtx, ustr, a)
			if sessCtx.Err() != nil {
				return // 会话已死（他流先死/关停）——死因归先死者不抢报
			}
			if status.Code(err) == codes.Unimplemented {
				log.Printf("WARN [mt5] %s OnOrderUpdate 网关未实现——平仓簿记走轮询兜底（当拍性降级，会话不动）", a.acct.Venue)
				return
			}
			profitErr <- fmt.Errorf("order_update 流死: %w", err)
			cancel()
		}()
	}
}
