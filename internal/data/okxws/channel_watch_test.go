package okxws

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func chanIn(dead []string, ch string) bool {
	for _, d := range dead {
		if d == ch {
			return true
		}
	}
	return false
}

// TestDeadFastChannels O-78593 锚：全局帧活不掩单频道死——books5 陈/缺席
// 入死面，tickers 活跃集为空时不作非法期望。
func TestDeadFastChannels(t *testing.T) {
	c := NewCollector(nil, nil)
	c.FullSub = true
	c.depth5Syms = []string{"NVDA-USDT-SWAP"}
	c.ctvFeed = func(ctx context.Context) (map[string]float64, error) {
		return map[string]float64{"NVDA-USDT-SWAP": 1}, nil
	}
	c.noteChannel("mark-price")
	c.noteChannel("index-tickers")
	c.chanLast["books5"] = time.Now().Add(-2 * time.Minute)

	dead := c.deadFastChannels([]string{"BTC-USDT-SWAP", "BTC-USDT"}, map[string]bool{"BTC-USDT-SWAP": true}, 75*time.Second)
	if len(dead) != 2 || !chanIn(dead, "tickers") || !chanIn(dead, "books5") || chanIn(dead, "mark-price") {
		t.Fatalf("分频道死面错（tickers 未出帧+books5 陈应死，mark-price 鲜应活）: %v", dead)
	}
	if got := c.deadFastChannels([]string{"BTC-USDT-SWAP", "BTC-USDT"}, map[string]bool{}, 75*time.Second); len(got) != 1 || got[0] != "books5" {
		t.Fatalf("空活跃集 tickers 不应判死: %v", got)
	}
	c.noteChannel("books5")
	if got := c.deadFastChannels([]string{"BTC-USDT-SWAP", "BTC-USDT"}, map[string]bool{}, 75*time.Second); len(got) != 0 {
		t.Fatalf("noteChannel 后 books5 应复鲜: %v", got)
	}
}

// TestExpectedFastChannelsMirrorUniverse O-78593 宇宙镜像锚：显式宇宙只有
// 现货时不得期望 mark-price、只有 SWAP/期货时不得期望 index-tickers——
// 期望集必须镜像真实订阅面，否则未订频道会制造重连空转。
func TestExpectedFastChannelsMirrorUniverse(t *testing.T) {
	c := NewCollector(nil, nil)
	c.FullSub = true
	spotOnly := c.expectedFastChannels([]string{"BTC-USDT"}, nil)
	if chanIn(spotOnly, "mark-price") || !chanIn(spotOnly, "index-tickers") {
		t.Fatalf("现货宇宙期望集错: %v", spotOnly)
	}
	swapOnly := c.expectedFastChannels([]string{"BTC-USDT-SWAP"}, nil)
	if !chanIn(swapOnly, "mark-price") || chanIn(swapOnly, "index-tickers") {
		t.Fatalf("SWAP 宇宙期望集错: %v", swapOnly)
	}
}

// TestTickersDynamicArmDisarm O-78593 动态期望锚：tickers 零→非零加订
// 须有首帧宽限窗，非零→零退订后静默合法；防「空仓后再开仓刚加订即判死」。
func TestTickersDynamicArmDisarm(t *testing.T) {
	c := NewCollector(nil, nil)
	active := map[string]bool{"BTC-USDT-SWAP": true}
	if dead := c.deadFastChannels(nil, active, 75*time.Second); !chanIn(dead, "tickers") {
		t.Fatalf("期望集内但未起表/未出帧的 tickers 应入死面: %v", dead)
	}
	c.armChannel("tickers")
	if dead := c.deadFastChannels(nil, active, 75*time.Second); len(dead) != 0 {
		t.Fatalf("加订宽限窗内 tickers 不应判死: %v", dead)
	}
	c.disarmChannel("tickers")
	if dead := c.deadFastChannels(nil, map[string]bool{}, 75*time.Second); len(dead) != 0 {
		t.Fatalf("退订撤表后空活跃集 tickers 静默应合法: %v", dead)
	}
}

// TestBooks5FrameCountsBeforeCTValReject O-78593 计数位锚：帧到即证订阅活。
// ctval 缺导致蒸馏拒落是下游数据前提病，重连修不了；不得误当频道死空转。
func TestBooks5FrameCountsBeforeCTValReject(t *testing.T) {
	c := NewCollector(nil, nil)
	c.depth5Syms = []string{"NVDA-USDT-SWAP"}
	c.ctvFeed = func(ctx context.Context) (map[string]float64, error) {
		return map[string]float64{}, nil
	}
	c.ctvAt = time.Now() // 禁触发后台重载 goroutine——本测只验活性计数位
	c.armChannel("books5")
	c.chanMu.Lock()
	c.chanLast["books5"] = time.Now().Add(-2 * time.Minute)
	c.chanMu.Unlock()

	frame := []byte(`{"arg":{"channel":"books5","instId":"NVDA-USDT-SWAP"},"data":[{"bids":[["100","1","0","1","0"]],"asks":[["101","1","0","1","0"]],"ts":"1761000000000"}]}`)
	c.handle(frame)
	if dead := c.deadFastChannels([]string{"BTC-USDT-SWAP", "BTC-USDT"}, map[string]bool{}, 75*time.Second); len(dead) != 0 {
		t.Fatalf("books5 帧到应续鲜——ctval 拒落不得误判订阅死: %v", dead)
	}
}

// TestSyncActiveSetArmWiring O-78593 接线锚：活跃集零→非零/非零→零
// 迁移必须真实驱动 tickers 起撤表——纯函数绿灯不能证明 syncActiveSet 接线。
func TestSyncActiveSetArmWiring(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}

	up := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	c := NewCollector(pool, nil)
	subTick := map[string]bool{}
	syms := []string{"WATCHA-USDT-SWAP", "WATCHA-USDT"}
	c.syncActiveSet(ctx, conn, syms, subTick)
	if len(subTick) != 0 {
		t.Fatalf("未种活跃策略前不得加订: %v", subTick)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd)
		VALUES('WATCHA-USDT-SWAP','funding-hedge','live',100)`); err != nil {
		t.Fatal(err)
	}
	c.syncActiveSet(ctx, conn, syms, subTick)
	if len(subTick) == 0 {
		t.Fatal("活跃策略种下后 tickers 未加订")
	}
	c.chanMu.Lock()
	_, armed := c.chanLast["tickers"]
	c.chanMu.Unlock()
	if !armed {
		t.Fatal("零→非零加订未起 tickers 活性表——下一拍将刚加订即判死")
	}

	if _, err := pool.Exec(ctx, `UPDATE fin_strategy SET state='retired'
		WHERE inst_id='WATCHA-USDT-SWAP'`); err != nil {
		t.Fatal(err)
	}
	c.syncActiveSet(ctx, conn, syms, subTick)
	if len(subTick) != 0 {
		t.Fatalf("退役后 tickers 未退订: %v", subTick)
	}
	c.chanMu.Lock()
	_, armed = c.chanLast["tickers"]
	c.chanMu.Unlock()
	if armed {
		t.Fatal("非零→零退订未撤 tickers 活性表——重入将吃陈旧戳")
	}

	if _, err := pool.Exec(ctx, `UPDATE fin_strategy SET state='live'
		WHERE inst_id='WATCHA-USDT-SWAP'`); err != nil {
		t.Fatal(err)
	}
	c.syncActiveSet(ctx, conn, syms, subTick)
	c.chanMu.Lock()
	at, armed := c.chanLast["tickers"]
	c.chanMu.Unlock()
	if !armed || time.Since(at) > 5*time.Second {
		t.Fatalf("零→非零重入未重新起表 armed=%v at=%v", armed, at)
	}
}

// TestRetryBackoffResetAfterStableConn O-78593 退避复位锚：稳定连接后的
// 普通断线不得继承历史连败顶格退避；未稳定连接保持收缩防重连风暴。
func TestRetryBackoffResetAfterStableConn(t *testing.T) {
	if got := retryBackoff(backoffMax, stableConn); got != backoffMin {
		t.Fatalf("稳定连接后退避未归零 got=%s want=%s", got, backoffMin)
	}
	if got := retryBackoff(16*time.Second, stableConn-time.Second); got != 16*time.Second {
		t.Fatalf("未稳定连接退避应保持 got=%s", got)
	}
}
