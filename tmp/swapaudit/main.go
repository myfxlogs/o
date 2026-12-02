// swapaudit —— O-54600 阶段② 一夜真仓 swap 终审工具。
// 授权面=仅 0.01 手 GOLD# 多单一笔跨 rollover 实收终审（工单钦定量
// 禁越）——子令 tzcheck（只读：ServerTimezone+SymGroup.MinLots+
// AccountSummary+RequiredMargin）/open（0.01 BUY 单笔）/audit
// （OpenedOrders swap 字段实读+OrderHistory）/close（平同一仓）。
// 瞬态竞态纪律在件：「Request processing error」=Market*Waiter 超时
// 非终败——退避 10s+OpenedOrders 仲裁残仓后限 3 试（mt5-trading-
// mutating 真户坑在案；平必带 Lots）。会话=共享 token 复挂，死则
// ConnectEx 重建不回写（cfdsurvey 同径）。
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"

	mt5pb "o/internal/gen/mtapi/mt5"
)

type sess struct {
	conn  *grpc.ClientConn
	mt5   mt5pb.MT5Client
	trade mt5pb.TradingClient
	pool  *pgxpool.Pool
	venue string
	tok   string
	ctx   context.Context // 带 id header 语境
}

// attach 共享 token 活性探+ConnectEx 死token重建（凭据=<venue>.mt5.*
// →bridge.mt5.* 回退；不回写共享行=消费腿纪律）。
func attach(ctx context.Context, pool *pgxpool.Pool, venue string) *sess {
	var raw string
	if err := pool.QueryRow(ctx, `SELECT value FROM app_config WHERE key=$1`,
		venue+".session_token").Scan(&raw); err != nil {
		log.Fatalf("共享会话行读败: %v", err)
	}
	var ss struct {
		Addr, Token string
	}
	if err := json.Unmarshal([]byte(raw), &ss); err != nil {
		log.Fatal("会话行坏体:", err)
	}
	cc, err := grpc.NewClient(ss.Addr,
		grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{})))
	if err != nil {
		log.Fatal("dial:", err)
	}
	s := &sess{conn: cc, mt5: mt5pb.NewMT5Client(cc),
		trade: mt5pb.NewTradingClient(cc), pool: pool,
		venue: venue, tok: ss.Token}
	s.ctx = metadata.NewOutgoingContext(ctx,
		metadata.New(map[string]string{"id": s.tok}))
	if !s.alive() {
		log.Printf("共享 token 死——ConnectEx 重建（凭据键域读，不回写）")
		get := func(k string) string {
			var v string
			for _, ns := range []string{venue + ".mt5.", "bridge.mt5."} {
				if e := pool.QueryRow(ctx, `SELECT value::text FROM app_config
					WHERE key=$1`, ns+k).Scan(&v); e == nil {
					return strings.Trim(v, `"`)
				}
			}
			log.Fatalf("凭据键 %s 缺", k)
			return ""
		}
		var login uint64
		fmt.Sscanf(get("login"), "%d", &login)
		c, cancel := context.WithTimeout(metadata.NewOutgoingContext(
			context.Background(), metadata.New(map[string]string{
				"id": fmt.Sprintf("swapaudit-%d", time.Now().UnixNano())})), 30*time.Second)
		r, cerr := mt5pb.NewConnectionClient(cc).ConnectEx(c,
			&mt5pb.ConnectExRequest{User: login,
				Password: get("password"), Server: get("server")})
		cancel()
		if cerr != nil || r.GetError() != nil {
			log.Fatalf("ConnectEx 败: %v / %+v", cerr, r.GetError())
		}
		s.tok = r.GetResult()
		s.ctx = metadata.NewOutgoingContext(ctx,
			metadata.New(map[string]string{"id": s.tok}))
		if !s.alive() {
			log.Fatal("重建后活性仍败")
		}
	}
	return s
}

func (s *sess) alive() bool {
	c, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	defer cancel()
	as, err := s.mt5.AccountSummary(c, &mt5pb.AccountSummaryRequest{Id: s.tok})
	if err != nil || as.GetError() != nil {
		return false
	}
	log.Printf("活性 ok equity=%.2f %s",
		as.GetResult().GetEquity(), as.GetResult().GetCurrency())
	return true
}

// positions 在册仓仲裁面（瞬态败后核残——禁信报错=未成交）。
func (s *sess) positions(sym string) []*mt5pb.Order {
	c, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	defer cancel()
	r, err := s.mt5.OpenedOrders(c, &mt5pb.OpenedOrdersRequest{Id: s.tok})
	if err != nil || r.GetError() != nil {
		log.Fatalf("OpenedOrders 败: %v / %+v", err, r.GetError())
	}
	var out []*mt5pb.Order
	for _, o := range r.GetResult() {
		if sym == "" || o.GetSymbol() == sym {
			out = append(out, o)
		}
	}
	return out
}

func main() {
	venue := flag.String("venue", "xmglobal", "")
	dsn := flag.String("dsn", "", "FIN_PG_DSN")
	sym := flag.String("sym", "GOLD#", "")
	cmd := flag.String("cmd", "tzcheck", "tzcheck|open|audit|close")
	vol := flag.Float64("vol", 0.01, "")
	flag.Parse()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, *dsn)
	if err != nil {
		log.Fatal("pg:", err)
	}
	defer pool.Close()
	s := attach(ctx, pool, *venue)
	defer s.conn.Close()

	switch *cmd {
	case "tzcheck": // 只读终审判时面
		c, cancel := context.WithTimeout(s.ctx, 15*time.Second)
		tz, err := s.mt5.ServerTimezone(c,
			&mt5pb.ServerTimezoneRequest{Id: s.tok})
		cancel()
		if err != nil || tz.GetError() != nil {
			log.Fatalf("ServerTimezone 败: %v / %+v", err, tz.GetError())
		}
		pr := symParams(s, *sym)
		sg := pr.GetResult().GetSymbolGroup()
		log.Printf("tz=%+.1f（rollover≈UTC %02d:00）sym=%s minLots=%.3f ct=%.0f swapType=%v swapL=%.3f swapS=%.3f",
			tz.GetResult(), int(24-tz.GetResult())%24, *sym,
			sg.GetMinLots(), pr.GetResult().GetSymbolInfo().GetContractSize(),
			sg.GetSwapType(), sg.GetSwapLong(), sg.GetSwapShort())
	case "open": // 0.01 多单一笔（pre: 无同符在册仓）
		if pp := s.positions(*sym); len(pp) > 0 {
			log.Fatalf("同符在册仓已存 ticket=%d——单笔律拦重复开", pp[0].GetTicket())
		}
		sg := symParams(s, *sym).GetResult().GetSymbolGroup()
		if ml := sg.GetMinLots(); *vol < ml {
			log.Fatalf("vol %.2f < minLots %.3f（量须实读禁字面量）", *vol, ml)
		}
		slip := uint64(50)
		cmt := "o54600-swapaudit"
		var tk int64
		for att := 1; att <= 3; att++ {
			c, cancel := context.WithTimeout(s.ctx, 30*time.Second)
			r, err := s.trade.OrderSend(c, &mt5pb.OrderSendRequest{
				Id: s.tok, Symbol: *sym,
				Operation: mt5pb.OrderType_OrderType_Buy,
				Volume:    *vol, Slippage: &slip, Comment: &cmt})
			cancel()
			if err == nil && r.GetError() == nil {
				tk = r.GetResult().GetTicket()
				log.Printf("OPEN ok ticket=%d %s %.2f", tk, *sym, *vol)
				break
			}
			ems := fmt.Sprintf("%v %+v", err, r.GetError())
			log.Printf("OPEN att%d 拒: %s", att, ems)
			if pp := s.positions(*sym); len(pp) > 0 {
				tk = pp[0].GetTicket()
				log.Printf("OPEN 仲裁：残仓已在 ticket=%d（报错≠未成交）", tk)
				break
			}
			if strings.Contains(ems, "Request processing") {
				time.Sleep(10 * time.Second)
				continue // Waiter 超时瞬态——退避重试
			}
			log.Fatalf("OPEN 终败类不试: %s", ems)
		}
		if tk == 0 {
			log.Fatal("OPEN 三试皆败且零残仓")
		}
	case "hist": // 历史单 swap 载荷扫——跨夜仓实收读数既有的=终审免等
		c, cancel := context.WithTimeout(s.ctx, 30*time.Second)
		hr, err := s.mt5.OrderHistory(c, &mt5pb.OrderHistoryRequest{
			Id:   s.tok,
			From: time.Now().AddDate(0, 0, -120).Format("2006-01-02T15:04:05"),
			To:   time.Now().Format("2006-01-02T15:04:05")})
		cancel()
		if err != nil || hr.GetError() != nil {
			log.Fatalf("OrderHistory 败: %v / %+v", err, hr.GetError())
		}
		n := 0
		for _, o := range hr.GetResult() {
			n++
			fmt.Printf("HIST tk=%d %s %s lots=%.2f open=%s close=%s swap=%.5f profit=%.5f\n",
				o.GetTicket(), o.GetSymbol(), o.GetOrderType(),
				o.GetLots(), o.GetOpenTime().AsTime().UTC().Format("01-02T15:04Z"),
				o.GetCloseTime().AsTime().UTC().Format("01-02T15:04Z"),
				o.GetSwap(), o.GetProfit())
		}
		log.Printf("HIST 120d 单数=%d", n)
	case "audit": // swap 字段实读（跨 rollover 后）
		pp := s.positions(*sym)
		if len(pp) == 0 {
			log.Fatalf("无 %s 在册仓", *sym)
		}
		o := pp[0]
		fmt.Printf("AUDIT ticket=%d sym=%s lots=%.2f openPx=%.5f open=%s swap=%.5f profit=%.5f comm=%.5f\n",
			o.GetTicket(), o.GetSymbol(), o.GetLots(), o.GetOpenPrice(),
			o.GetOpenTime().AsTime().UTC().Format(time.RFC3339),
			o.GetSwap(), o.GetProfit(), o.GetCommission())
	case "close": // 平同符全部在册仓（本票=单笔）
		for att := 1; att <= 3; att++ {
			pp := s.positions(*sym)
			if len(pp) == 0 {
				log.Printf("CLOSE ok：零在册（清仓态）")
				return
			}
			o := pp[0]
			c, cancel := context.WithTimeout(s.ctx, 30*time.Second)
			lots := o.GetLots()
			r, err := s.trade.OrderClose(c, &mt5pb.OrderCloseRequest{
				Id: s.tok, Ticket: o.GetTicket(), Lots: &lots})
			cancel()
			if err == nil && r.GetError() == nil {
				log.Printf("CLOSE ok ticket=%d", o.GetTicket())
				continue // 复核在册面直至零
			}
			log.Printf("CLOSE att%d 拒: %v %+v（仲裁续）", att, err, r.GetError())
			time.Sleep(10 * time.Second)
		}
		log.Fatalf("CLOSE 三试后仍在册: %v", s.positions(*sym))
	default:
		log.Fatal("cmd 未知: " + *cmd)
	}
}

func symParams(s *sess, sym string) *mt5pb.SymbolParamsReply {
	c, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	defer cancel()
	pr, err := s.mt5.SymbolParams(c,
		&mt5pb.SymbolParamsRequest{Id: s.tok, Symbol: sym})
	if err != nil || pr.GetError() != nil {
		log.Fatalf("SymbolParams %s 败: %v / %+v", sym, err, pr.GetError())
	}
	return pr
}
