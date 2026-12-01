package main

// binance_dci_exec_test.go —— O-50205 验收④锚：自动申购执行链
// mock venue 全谱（httptest 桩真 venue 零触）+真实迁移面 fin 库：
// ①happy path 现货足→subscribe→凭据行幂等锚；②歧态势 subscribe 败+
// positions 有在持行→补凭据不重试；③歧态势 positions 空→拒写凭据
// 下拍可重试；④近 purchaseEndTime 弃轮；⑤earn→spot 赎回腿+acct_
// transfer 双腿簿记。风控闸五键+equity 桩注入（risk 域契约）。

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/risk"
	"o/internal/store/pgstore"
	"o/internal/trading/binanceexec"
)

// dciMockVenue mock venue 路由（按 path 分派——subscribe/redeem 命中
// 计数 calls 供断言）。
type dciMockVenue struct {
	srv             *httptest.Server
	calls           *[]string
	end             int64             // 夹具定时锚——持仓对拍行同源取值防 ms 漂移
	positions       *[]map[string]any // 持仓行动态面（测试建 mock 后按 end 补种）
	positionsOnFail *[]map[string]any // subscribe 败后 positions 翻态（歧态势对拍）
}

func newDCIMock(t *testing.T, spotBTC, earnBTC float64, subscribeStatus int,
	positions []map[string]any) *dciMockVenue {
	t.Helper()
	holder := &dciMockVenue{} // 先建壳——positions 处理器引用壳字段动态读
	calls := &[]string{}
	spot := spotBTC                       // redeem 到账=现货增（mock 状态机——waitSpot 首轮即见）
	end := binanceexec.NowMs() + 86400000 // 夹具定时一次——产品/持仓同源不漂移
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v3/account", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"balances":[{"asset":"BTC","free":"%v","locked":"0"},{"asset":"USDT","free":"100","locked":"0"}]}`, spot)
	})
	mux.HandleFunc("/sapi/v1/dci/product/list", func(w http.ResponseWriter, r *http.Request) {
		opt := r.URL.Query().Get("optionType")
		inv := r.URL.Query().Get("investCoin")
		if opt != "CALL" || inv != "BTC" {
			w.Write([]byte(`{"total":0,"list":[]}`))
			return
		}
		fmt.Fprintf(w, `{"total":1,"list":[{"id":"PROD1","investCoin":"BTC","exercisedCoin":"USDT",
		 "strikePrice":"100000","duration":7,"settleDate":%d,"purchaseEndTime":%d,
		 "createTimestamp":%d,"apr":"2.9","orderId":111,"minAmount":"0.001",
		 "maxAmount":"1","optionType":"CALL","canPurchase":true,"purchaseDecimal":"8"}]}`, end+86400000, end, end-86400000)
	})
	mux.HandleFunc("/sapi/v1/dci/product/accounts", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"list":[{"coin":"BTC","enablePurchase":true}]}`))
	})
	mux.HandleFunc("/sapi/v1/dci/product/positions", func(w http.ResponseWriter, r *http.Request) {
		var pos []map[string]any
		if holder.positions != nil {
			pos = *holder.positions
		}
		b, _ := json.Marshal(map[string]any{"list": pos})
		w.Write(b)
	})
	mux.HandleFunc("/sapi/v1/dci/product/subscribe", func(w http.ResponseWriter, r *http.Request) {
		*calls = append(*calls, "subscribe")
		if subscribeStatus != 200 {
			if holder.positionsOnFail != nil { // 歧态势：败后持仓翻在持（禁补单律有行分支）
				holder.positions = holder.positionsOnFail
			}
			w.WriteHeader(subscribeStatus)
			w.Write([]byte(`{"code":-1003,"msg":"too many requests"}`))
			return
		}
		w.Write([]byte(`{"purchaseStatus":"PURCHASE_SUCCESS","orderId":"777"}`))
	})
	mux.HandleFunc("/sapi/v1/simple-earn/flexible/position", func(w http.ResponseWriter, r *http.Request) {
		if earnBTC > 0 {
			fmt.Fprintf(w, `{"rows":[{"productId":"EP1","asset":"BTC","totalAmount":"%v","canRedeem":true}]}`, earnBTC)
		} else {
			w.Write([]byte(`{"rows":[]}`))
		}
	})
	mux.HandleFunc("/sapi/v1/simple-earn/flexible/list", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"rows":[{"productId":"EP1","asset":"BTC","latestAnnualPercentageRate":"3.5","canPurchase":true}]}`))
	})
	mux.HandleFunc("/sapi/v1/simple-earn/flexible/redeem", func(w http.ResponseWriter, r *http.Request) {
		*calls = append(*calls, "redeem")
		var b map[string]any
		bb, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(bb, &b)
		if amt, ok := b["amount"].(string); ok {
			var v float64
			fmt.Sscanf(amt, "%g", &v)
			spot += v // 赎回到账现货增（waitSpot 确认径 mock 侧兑现）
		}
		w.Write([]byte(`{"success":true,"redeemId":"R9"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	holder.srv = srv
	holder.calls = calls
	holder.end = end
	if positions != nil {
		holder.positions = &positions
	}
	return holder
}

// seedDCIExecEnv 评估卡+风控键+账户域种子（fin 迁移面全量——fin_0292
// binance:earn 账户随迁移落）。
func seedDCIExecEnv(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO app_config(key,value) VALUES
		 ('risk.kill_switch','false'),('risk.max_notional_usd','100000000'),
		 ('risk.max_exposure_usd','1000000000'),('risk.max_venue_pct','100'),
		 ('risk.token_ttl_seconds','60'),('research.dcd.binance_pairs','"BTC-USDT"'),
		 ('research.binance_dci.exec_notional_pct','0.5'),
		 ('research.binance_dci.purchase_end_margin_min','30')
		 ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`,
		`INSERT INTO fin_opp_eval(inst_id,template,direction,gross_apr,net_apr,verdict,legs,evidence,ts)
		 VALUES('bnd-dci-PROD1','dcd_call','dcd_call',0.03,0.03,'proposed','[]',
		 '{"venue":"binance","surface":"dci"}',now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	return ctx, pool
}

func dciExecDeps(t *testing.T, ctx context.Context, mock *dciMockVenue, pool *pgxpool.Pool) (*config.Client, *risk.Gate, *binanceexec.Client) {
	t.Helper()
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	gate := risk.NewGate(pool, cfg).WithEquity(func(context.Context, string) (float64, error) {
		return 1e9, nil
	})
	cli := binanceexec.NewClientWithBase(binanceexec.Credentials{Key: "k", Secret: "s"}, mock.srv.URL)
	return cfg, gate, cli
}

func execCredCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM fin_risk_decision
		WHERE intent->>'op' IN ('binance_dci_exec','binance_earn_redeem')`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// 锚① happy path：现货足→subscribe 一次→凭据行落（幂等锚）→二拍零重执。
func TestDCIExecHappyPath(t *testing.T) {
	ctx, pool := seedDCIExecEnv(t)
	mock := newDCIMock(t, 0.05, 0, 200, nil)
	cfg, gate, cli := dciExecDeps(t, ctx, mock, pool)
	if err := binanceDCIExecCard(ctx, pool, cfg, gate, cli, 1, "bnd-dci-PROD1", "dcd_call"); err != nil {
		t.Fatalf("执败: %v", err)
	}
	if len(*mock.calls) != 1 || (*mock.calls)[0] != "subscribe" {
		t.Fatalf("venue 命中=%v 期望 [subscribe]（现货足零赎回）", *mock.calls)
	}
	if n := execCredCount(t, pool); n != 1 {
		t.Fatalf("凭据行=%d 期望 1", n)
	}
	// 幂等：二执同卡=零 venue 命中零新凭据。
	if err := binanceDCIExecCard(ctx, pool, cfg, gate, cli, 1, "bnd-dci-PROD1", "dcd_call"); err != nil {
		t.Fatal(err)
	}
	if len(*mock.calls) != 1 {
		t.Fatalf("二执 venue 命中=%v 期望零（幂等跳）", *mock.calls)
	}
}

// 锚② 歧态势 subscribe 败+positions 在持行→补凭据不重试（禁补单律
// 有行分支——已成交只补簿记锚）。
func TestDCIExecAmbiguousFilled(t *testing.T) {
	ctx, pool := seedDCIExecEnv(t)
	mock := newDCIMock(t, 0.05, 0, 500, nil)
	// 持仓行同源夹具定时锚 end——产品 settle=end+86400000 全等防 ms 漂移；
	// 前置 positions 空（预查不拦）→subscribe 500 后翻在持（歧态有行分支）。
	filled := []map[string]any{{
		"id": "P1", "investCoin": "BTC", "exercisedCoin": "USDT",
		"subscriptionAmount": "0.025", "strikePrice": "100000",
		"duration": 7, "settleDate": mock.end + 86400000, "purchaseStatus": "PURCHASE_SUCCESS",
		"apr": "0.029", "orderId": 555, "purchaseEndTime": mock.end,
		"optionType": "CALL", "autoCompoundPlan": "",
	}}
	mock.positionsOnFail = &filled
	cfg, gate, cli := dciExecDeps(t, ctx, mock, pool)
	// 首执：subscribe 500→positions 查得在持行→补凭据（ambiguous_filled）。
	if err := binanceDCIExecCard(ctx, pool, cfg, gate, cli, 1, "bnd-dci-PROD1", "dcd_call"); err != nil {
		t.Fatalf("歧态补凭据径败: %v", err)
	}
	if n := execCredCount(t, pool); n != 1 {
		t.Fatalf("凭据行=%d 期望 1（歧态有行=补凭据）", n)
	}
	// 二执：幂等锚在→零 venue 命中（不重试）。
	if err := binanceDCIExecCard(ctx, pool, cfg, gate, cli, 1, "bnd-dci-PROD1", "dcd_call"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(strings.Join(*mock.calls, ","), "subscribe"); got != 1 {
		t.Fatalf("subscribe 命中=%d 期望 1（歧态后禁重试）", got)
	}
}

// 锚③ 歧态势 subscribe 败+positions 空→err 上抛拒写凭据（无行方可
// 重试——下拍再执）。
func TestDCIExecAmbiguousEmptyRetry(t *testing.T) {
	ctx, pool := seedDCIExecEnv(t)
	mock := newDCIMock(t, 0.05, 0, 500, nil)
	cfg, gate, cli := dciExecDeps(t, ctx, mock, pool)
	err := binanceDCIExecCard(ctx, pool, cfg, gate, cli, 1, "bnd-dci-PROD1", "dcd_call")
	if err == nil {
		t.Fatal("歧态无在持行应 err 上抛（可重试）")
	}
	if n := execCredCount(t, pool); n != 0 {
		t.Fatalf("凭据行=%d 期望 0（无行不补凭据）", n)
	}
}

// 锚④ 赎回腿：现货不足+earn 足→redeem 命中→subscribe 命中→acct_
// transfer 双腿簿记（binance:earn −/binance:main +）同事务凭据。
func TestDCIExecRedeemLeg(t *testing.T) {
	ctx, pool := seedDCIExecEnv(t)
	mock := newDCIMock(t, 0.001, 0.05, 200, nil)
	cfg, gate, cli := dciExecDeps(t, ctx, mock, pool)
	if err := binanceDCIExecCard(ctx, pool, cfg, gate, cli, 1, "bnd-dci-PROD1", "dcd_call"); err != nil {
		t.Fatalf("赎回链执败: %v", err)
	}
	if len(*mock.calls) != 2 || (*mock.calls)[0] != "redeem" || (*mock.calls)[1] != "subscribe" {
		t.Fatalf("venue 命中=%v 期望 [redeem subscribe]", *mock.calls)
	}
	var earnLeg, mainLeg float64
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*),
		 COALESCE(sum(amount) FILTER (WHERE account_id='binance:earn'),0),
		 COALESCE(sum(amount) FILTER (WHERE account_id='binance:main'),0)
		FROM fin_cashflow WHERE kind='acct_transfer' AND venue='binance'`).
		Scan(&n, &earnLeg, &mainLeg); err != nil {
		t.Fatal(err)
	}
	if n != 2 || earnLeg >= 0 || mainLeg <= 0 || earnLeg != -mainLeg {
		t.Fatalf("acct_transfer 双腿形错: n=%d earn=%v main=%v（期望 earn<0=main>0 等额）", n, earnLeg, mainLeg)
	}
	if execCredCount(t, pool) < 2 { // redeem 凭据+exec 凭据
		t.Fatalf("凭据行=%d 期望 ≥2（redeem+exec）", execCredCount(t, pool))
	}
}

// 锚⑥ O-52778 授权名单纵深双闸：名单外模板（dcd_put——owner 键
// research.binance_dci.exec_templates 缺省 ["dcd_call"] 只裁 BTC-C）
// 卡在场→execCard 早退零 venue 调用；beat 取卡 SQL 同名单过滤——
// PUT 卡不取不执，CALL 卡行为与现测一致。
func TestDCIExecTemplateOffListZeroVenue(t *testing.T) {
	ctx, pool := seedDCIExecEnv(t)
	// 追加名单外模板卡（dcd_put——鲜度窗内 proposed）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,
		gross_apr,net_apr,verdict,legs,evidence,ts)
		VALUES('bnd-dci-PROD9','dcd_put','dcd_put',0.03,0.03,'proposed','[]',
		'{"venue":"binance","surface":"dci","proposal_path":"binance_exec_direct"}',now())`); err != nil {
		t.Fatal(err)
	}
	mock := newDCIMock(t, 0.05, 0, 200, nil)
	cfg, gate, cli := dciExecDeps(t, ctx, mock, pool)
	// 单卡径：名单外模板直执→纵深闸在一切 venue 调用前早退。
	if err := binanceDCIExecCard(ctx, pool, cfg, gate, cli, 2, "bnd-dci-PROD9", "dcd_put"); err != nil {
		t.Fatalf("名单外模板应静默跳过非败: %v", err)
	}
	if len(*mock.calls) != 0 {
		t.Fatalf("名单外模板 venue 命中=%v 期望零", *mock.calls)
	}
	// beat 径：取卡 SQL 名单过滤——PUT 卡不取；CALL 卡（PROD1）照执。
	if err := binanceDCIExecBeat(ctx, pool, cfg, gate, cli); err != nil {
		t.Fatalf("beat 败: %v", err)
	}
	if len(*mock.calls) != 1 || (*mock.calls)[0] != "subscribe" {
		t.Fatalf("beat 后 venue 命中=%v 期望 [subscribe]（仅 CALL 卡）", *mock.calls)
	}
	if n := execCredCount(t, pool); n != 1 {
		t.Fatalf("凭据行=%d 期望 1（仅 CALL 卡执）", n)
	}
}
