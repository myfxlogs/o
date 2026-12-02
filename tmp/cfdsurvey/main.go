// cfdsurvey —— O-54599 CFD 机会面普查只读探针。
// 共享会话 token 复挂（app_config <venue>.session_token——消费腿同 mt5.Client）。
// 输出: params_<venue>.json（SymbolInfo+SymGroup+quote 实拉）+ hist_<sym>_<TF>.csv。
// 禁线：零 mutating RPC——仅 AccountSummary/SymbolList/SymbolParams/GetQuote/
// PriceHistory 五族只读面（token 死仅 ConnectEx 重建，永不 Disconnect/回写）。
package main

import (
	"context"
	"crypto/tls"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"

	mt5pb "o/internal/gen/mtapi/mt5"
)

type symSpec struct {
	Symbol       string  `json:"symbol"`
	Digits       int32   `json:"digits"`
	Points       float64 `json:"points"`
	Spread       int32   `json:"spread_points"`
	TickValue    float64 `json:"tick_value"`
	TickSize     float64 `json:"tick_size"`
	ContractSize float64 `json:"contract_size"`
	Currency     string  `json:"currency"`
	ProfitCcy    string  `json:"profit_ccy"`
	MarginCcy    string  `json:"margin_ccy"`
	SwapLong     float64 `json:"swap_long"`
	SwapShort    float64 `json:"swap_short"`
	SwapType     int32   `json:"swap_type"`
	Bid          float64 `json:"bid"`
	Ask          float64 `json:"ask"`
	QuoteAge     string  `json:"quote_age"`
	SpreadAbs    float64 `json:"spread_abs"`
	SpreadBps    float64 `json:"spread_bps"`
}

func main() {
	venue := flag.String("venue", "xmglobal", "")
	dsn := flag.String("dsn", "", "FIN_PG_DSN")
	out := flag.String("out", "out", "")
	syms := flag.String("syms", "", "逗分显式符号集（缺省=symbollist 过滤）")
	histD := flag.Bool("histd", true, "拉日线 2.5y")
	histH := flag.Bool("histh", false, "拉小时线 200d")
	flag.Parse()

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, *dsn)
	if err != nil {
		log.Fatal("pg:", err)
	}
	defer pool.Close()
	var raw string
	if err := pool.QueryRow(ctx, `SELECT value FROM app_config WHERE key=$1`,
		*venue+".session_token").Scan(&raw); err != nil {
		log.Fatalf("共享会话行读败 %s.session_token: %v", *venue, err)
	}
	var ss struct {
		Addr  string `json:"addr"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal([]byte(raw), &ss); err != nil {
		log.Fatal("会话行坏体:", err)
	}
	log.Printf("venue=%s addr=%s token=%s…", *venue, ss.Addr, ss.Token[:8])

	cc, err := grpc.NewClient(ss.Addr, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{})))
	if err != nil {
		log.Fatal("dial:", err)
	}
	defer cc.Close()
	conn := mt5pb.NewConnectionClient(cc)
	mt5c := mt5pb.NewMT5Client(cc)
	qh := mt5pb.NewQuoteHistoryClient(cc)

	// 活性探（AccountSummary——CheckAlive 同径钦定件）；token 死则
	// ConnectEx 重建（业主授权户+只读研究面——session 立非 mutating，
	// mt5-trading-mutating 面禁用令仍生效）。
	ctx = metadata.NewOutgoingContext(ctx, metadata.New(map[string]string{"id": ss.Token}))
	c, cancel := context.WithTimeout(ctx, 15*time.Second)
	as, err := mt5c.AccountSummary(c, &mt5pb.AccountSummaryRequest{Id: ss.Token})
	cancel()
	if err != nil || as.GetError() != nil {
		log.Printf("共享 token 死（%v / %+v）——ConnectEx 重建会话", err, as.GetError())
		ns := *venue + ".mt5"
		get := func(k string) string {
			var v string
			if err := pool.QueryRow(ctx, `SELECT value::text FROM app_config WHERE key=$1`,
				ns+"."+k).Scan(&v); err != nil {
				if err := pool.QueryRow(ctx, `SELECT value::text FROM app_config WHERE key=$1`,
					"bridge.mt5."+k).Scan(&v); err != nil {
					log.Fatalf("凭据键 %s.%s/bridge.mt5.%s 均缺: %v", ns, k, k, err)
				}
			}
			return strings.Trim(v, `"`)
		}
		sid := fmt.Sprintf("cfdsurvey-%d", time.Now().UnixNano())
		lctx, lc := context.WithTimeout(metadata.NewOutgoingContext(context.Background(),
			metadata.New(map[string]string{"id": sid})), 30*time.Second)
		var loginU uint64
		fmt.Sscanf(get("login"), "%d", &loginU)
		r, cerr := conn.ConnectEx(lctx, &mt5pb.ConnectExRequest{
			User: loginU, Password: get("password"), Server: get("server")})
		lc()
		if cerr != nil || r.GetError() != nil {
			log.Fatalf("ConnectEx 败: %v / %+v", cerr, r.GetError())
		}
		ss.Token = r.GetResult()
		log.Printf("ConnectEx ok token=%s…（本会话不回写共享行——消费腿纪律）", ss.Token[:8])
		ctx = metadata.NewOutgoingContext(ctx, metadata.New(map[string]string{"id": ss.Token}))
		c, cancel = context.WithTimeout(ctx, 15*time.Second)
		as, err = mt5c.AccountSummary(c, &mt5pb.AccountSummaryRequest{Id: ss.Token})
		cancel()
		if err != nil || as.GetError() != nil {
			log.Fatalf("重建后 AccountSummary 仍败: %v / %+v", err, as.GetError())
		}
	}
	log.Printf("活性 ok equity=%.2f %s", as.GetResult().GetEquity(), as.GetResult().GetCurrency())

	// 符号面
	var targets []string
	if *syms != "" {
		targets = strings.Split(*syms, ",")
	} else {
		c, cancel = context.WithTimeout(ctx, 30*time.Second)
		lr, err := mt5c.SymbolList(c, &mt5pb.SymbolListRequest{Id: ss.Token})
		cancel()
		if err != nil || lr.GetError() != nil {
			log.Fatalf("SymbolList 败: %v / %+v", err, lr.GetError())
		}
		all := lr.GetResult()
		log.Printf("SymbolList n=%d", len(all))
		want := []string{"EURUSD", "USDJPY", "GBPUSD", "AUDUSD", "AUDJPY",
			"USDCHF", "USDCAD", "NZDUSD", "EURJPY", "GBPJPY", "GOLD",
			"BTCUSD", "XAUUSD"}
		for _, w := range want {
			hit := ""
			for _, s := range all {
				if s == w || s == w+"#" || s == w+"m" || s == w+".pro" {
					hit = s
					break
				}
			}
			if hit != "" {
				targets = append(targets, hit)
			} else {
				log.Printf("候选 %s 无对位（list 无直名/方言尾）", w)
			}
		}
	}
	log.Printf("target=%v", targets)

	// 规格+报价实拉
	os.MkdirAll(*out, 0o755)
	var specs []symSpec
	for _, s := range targets {
		c, cancel = context.WithTimeout(ctx, 15*time.Second)
		pr, err := mt5c.SymbolParams(c, &mt5pb.SymbolParamsRequest{Id: ss.Token, Symbol: s})
		cancel()
		if err != nil || pr.GetError() != nil {
			log.Printf("SymbolParams %s 败: %v %+v", s, err, pr.GetError())
			continue
		}
		si := pr.GetResult().GetSymbolInfo()
		sg := pr.GetResult().GetSymbolGroup()
		sp := symSpec{Symbol: s}
		if si != nil {
			sp.Digits = si.GetDigits()
			sp.Points = si.GetPoints()
			sp.Spread = si.GetSpread()
			sp.TickValue = si.GetTickValue()
			sp.TickSize = si.GetTickSize()
			sp.ContractSize = si.GetContractSize()
			sp.Currency = si.GetCurrency()
			sp.ProfitCcy = si.GetProfitCurrency()
			sp.MarginCcy = si.GetMarginCurrency()
		}
		if sg != nil {
			sp.SwapLong = sg.GetSwapLong()
			sp.SwapShort = sg.GetSwapShort()
			sp.SwapType = int32(sg.GetSwapType())
		}
		c, cancel = context.WithTimeout(ctx, 10*time.Second)
		qr, err := mt5c.GetQuote(c, &mt5pb.GetQuoteRequest{Id: ss.Token, Symbol: s})
		cancel()
		if err == nil && qr.GetError() == nil && qr.GetResult() != nil {
			q := qr.GetResult()
			sp.Bid, sp.Ask = q.GetBid(), q.GetAsk()
			sp.QuoteAge = time.Since(q.GetTime().AsTime()).Truncate(time.Second).String()
			if sp.Ask > 0 {
				sp.SpreadAbs = sp.Ask - sp.Bid
				sp.SpreadBps = sp.SpreadAbs / ((sp.Ask + sp.Bid) / 2) * 1e4
			}
		} else {
			log.Printf("GetQuote %s 败: %v %+v", s, err, qr.GetError())
		}
		specs = append(specs, sp)
		log.Printf("%s swapL=%.3f swapS=%.3f spread=%dpt bid=%.5f ask=%.5f ct=%.0f",
			s, sp.SwapLong, sp.SwapShort, sp.Spread, sp.Bid, sp.Ask, sp.ContractSize)
		time.Sleep(200 * time.Millisecond)
	}
	b, _ := json.MarshalIndent(specs, "", "  ")
	os.WriteFile(filepath.Join(*out, fmt.Sprintf("params_%s.json", *venue)), b, 0o644)

	// 历史拉取
	if *histD || *histH {
		for _, s := range targets {
			if *histD {
				pullHist(ctx, qh, ss.Token, s, "D1", 1440,
					time.Now().AddDate(-2, -6, 0), time.Now(), *out)
			}
			if *histH {
				pullHist(ctx, qh, ss.Token, s, "H1", 60,
					time.Now().AddDate(0, -7, 0), time.Now(), *out)
			}
			time.Sleep(300 * time.Millisecond)
		}
	}
}

func pullHist(ctx context.Context, qh mt5pb.QuoteHistoryClient, tok, sym, tag string,
	tf int32, from, to time.Time, out string) {
	c, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	r, err := qh.PriceHistory(c, &mt5pb.PriceHistoryRequest{
		Id: tok, Symbol: sym,
		From:      from.Format("2006-01-02T15:04:05"),
		To:        to.Format("2006-01-02T15:04:05"),
		TimeFrame: tf,
	})
	if err != nil || r.GetError() != nil {
		log.Printf("PriceHistory %s %s 败: %v %+v", sym, tag, err, r.GetError())
		return
	}
	bars := r.GetResult()
	fn := filepath.Join(out, fmt.Sprintf("hist_%s_%s.csv", sanitize(sym), tag))
	f, err := os.Create(fn)
	if err != nil {
		log.Printf("写 %s 败: %v", fn, err)
		return
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"time", "open", "high", "low", "close", "tickvol", "spread"})
	for _, b := range bars {
		w.Write([]string{
			b.GetTime().AsTime().UTC().Format("2006-01-02T15:04:05Z"),
			strconv.FormatFloat(b.GetOpenPrice(), 'f', -1, 64),
			strconv.FormatFloat(b.GetHighPrice(), 'f', -1, 64),
			strconv.FormatFloat(b.GetLowPrice(), 'f', -1, 64),
			strconv.FormatFloat(b.GetClosePrice(), 'f', -1, 64),
			strconv.FormatUint(b.GetTickVolume(), 10),
			strconv.Itoa(int(b.GetSpread())),
		})
	}
	log.Printf("hist %s %s n=%d [%s..%s] → %s", sym, tag, len(bars),
		bars[0].GetTime().AsTime().Format("2006-01-02"),
		bars[len(bars)-1].GetTime().AsTime().Format("2006-01-02"), fn)
}

func sanitize(s string) string {
	r := ""
	for _, ch := range s {
		if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' {
			r += string(ch)
		} else {
			r += "_"
		}
	}
	return r
}
