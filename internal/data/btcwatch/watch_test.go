// watch_test.go —— O-47513 桩测：首拍回放落证/已见集去重锚/未确认
// 与他址 vout 滤/5xx 三连拍 feed断更 一次报/非 5xx 静默/备端点回退/
// 回放帽 50/落账半途败幂等续推。httptest 桩 esplora 面+内存 Store 桩。
package btcwatch

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeStore 内存证据面桩——seen 即已报集（ReportDeposit 落行同步
// 入 seen 模拟 append-only 账面自见）。
type fakeStore struct {
	seen       map[string]struct{}
	notes      []string
	breaks     []string
	failOnceTx string // 含此 txid 的下一次 ReportDeposit 败一次（半途败桩）
	failedOnce bool
}

func newFakeStore() *fakeStore { return &fakeStore{seen: map[string]struct{}{}} }

func (f *fakeStore) SeenTxids(context.Context) (map[string]struct{}, error) {
	return f.seen, nil
}

func (f *fakeStore) ReportDeposit(_ context.Context, note string) error {
	if f.failOnceTx != "" && !f.failedOnce && strings.Contains(note, "txid="+f.failOnceTx) {
		f.failedOnce = true
		return fmt.Errorf("桩败")
	}
	f.notes = append(f.notes, note)
	for _, fld := range strings.Fields(note) {
		if txid, ok := strings.CutPrefix(fld, "txid="); ok {
			f.seen[txid] = struct{}{}
		}
	}
	return nil
}

func (f *fakeStore) ReportFeedBreak(_ context.Context, note string) error {
	f.breaks = append(f.breaks, note)
	return nil
}

// txJSON 造一笔 esplora tx 行（confirmed/vout 付盯址可调）。
func txJSON(txid string, confirmed bool, bh, bt int64, addr string, sats ...int64) string {
	var vouts strings.Builder
	for i, s := range sats {
		if i > 0 {
			vouts.WriteByte(',')
		}
		vouts.WriteString(fmt.Sprintf(`{"scriptpubkey_address":%q,"value":%d}`, addr, s))
	}
	return fmt.Sprintf(`{"txid":%q,"status":{"confirmed":%v,"block_height":%d,"block_time":%d},"vout":[%s]}`,
		txid, confirmed, bh, bt, vouts.String())
}

// stub esplora 桩——txsCode!=0 时 /txs 回该码（5xx 桩）；tip=链尖高文本。
type stub struct {
	txsBody string
	txsCode int
	tip     string
}

func (s *stub) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/txs"):
			if s.txsCode != 0 {
				w.WriteHeader(s.txsCode)
				return
			}
			w.Write([]byte(s.txsBody))
		case strings.HasSuffix(r.URL.Path, "/height"):
			w.Write([]byte(s.tip))
		default:
			w.WriteHeader(404)
		}
	})
}

// newWatch 单端点桩服装配（eps=[srv.URL]——双端点测自建）。
func newWatch(t *testing.T, st *stub) (*Watcher, *fakeStore) {
	t.Helper()
	srv := httptest.NewServer(st.handler())
	t.Cleanup(srv.Close)
	fs := newFakeStore()
	w := New(fs)
	w.eps = []string{srv.URL}
	return w, fs
}

func rfc3339(unix int64) string {
	return time.Unix(unix, 0).UTC().Format(time.RFC3339)
}

// TestFirstBeatReplayAndDedup 验收锚①+②：首拍回放确认入金落证行
// （字段全形）→次拍已见集去重零重报。
func TestFirstBeatReplayAndDedup(t *testing.T) {
	txA := "aa" + strings.Repeat("1", 62)
	txB := "bb" + strings.Repeat("2", 62)
	body := `[` + strings.Join([]string{
		txJSON(txA, true, 100, 1700000000, WatchAddr, 500000, 97250), // 双 vout 并账 597250
		txJSON(txB, true, 90, 1699990000, WatchAddr, 400000),
		txJSON("cc"+strings.Repeat("3", 62), false, 0, 0, WatchAddr, 999),              // 未确认跳
		txJSON("dd"+strings.Repeat("4", 62), true, 80, 1699980000, "1OtherAddrX", 777), // 他址跳
	}, ",") + `]`
	st := &stub{txsBody: body, tip: "200"}
	w, fs := newWatch(t, st)

	w.Beat(context.Background())
	if len(fs.notes) != 2 {
		t.Fatalf("首拍应落 2 行证据（双vout并账+他址/未确滤）: %d", len(fs.notes))
	}
	// 升序=txB(1699990000) 先于 txA(1700000000)
	if !strings.Contains(fs.notes[0], "txid="+txB) {
		t.Fatalf("回放应块时升序: %q", fs.notes[0])
	}
	n := fs.notes[0]
	for _, want := range []string{
		"btc_addr=" + WatchAddr, "sat=400000", "btc=0.00400000",
		"conf_at=" + rfc3339(1699990000), "owner_share_x3=1", "conf=111", // 200-90+1
	} {
		if !strings.Contains(n, want) {
			t.Fatalf("证据行缺件 %q: %q", want, n)
		}
	}
	if !strings.Contains(fs.notes[1], "sat=597250") || !strings.Contains(fs.notes[1], "conf=101") {
		t.Fatalf("双 vout 并账/conf 失: %q", fs.notes[1])
	}
	w.Beat(context.Background())
	if len(fs.notes) != 2 {
		t.Fatalf("次拍已见集去重应零重报: %d", len(fs.notes))
	}
}

// TestSeenSeedAnchor 验收锚②：txid 已入已见集→不重报（种子集径）。
func TestSeenSeedAnchor(t *testing.T) {
	txid := "ee" + strings.Repeat("5", 62)
	st := &stub{txsBody: `[` + txJSON(txid, true, 100, 1700000000, WatchAddr, 1000) + `]`, tip: "200"}
	w, fs := newWatch(t, st)
	fs.seen[txid] = struct{}{}
	w.Beat(context.Background())
	if len(fs.notes) != 0 {
		t.Fatalf("已见集种子 txid 不应重报: %v", fs.notes)
	}
}

// TestReplayCap 验收锚①帽：61 笔确认入金→首拍帽 50 行，次拍续推余 11。
func TestReplayCap(t *testing.T) {
	var parts []string
	for i := 0; i < 61; i++ {
		parts = append(parts, txJSON(fmt.Sprintf("tx%058d", i), true, 100, int64(1600000000+i), WatchAddr, 100))
	}
	st := &stub{txsBody: "[" + strings.Join(parts, ",") + "]", tip: "200"}
	w, fs := newWatch(t, st)
	w.Beat(context.Background())
	if len(fs.notes) != replayCap {
		t.Fatalf("回放帽应 %d 行: %d", replayCap, len(fs.notes))
	}
	w.Beat(context.Background())
	if len(fs.notes) != 61 {
		t.Fatalf("次拍续推应补满 61: %d", len(fs.notes))
	}
}

// Test5xxStreakSignalsOnce 验收锚③：5xx 连三拍→feed断更 一行；四拍
// 仍一行；恢复清零后再断三连拍可再报（deadSig 复位）。
func Test5xxStreakSignalsOnce(t *testing.T) {
	st := &stub{txsBody: `[]`, txsCode: 500, tip: "200"}
	w, fs := newWatch(t, st)
	for i := 0; i < 4; i++ {
		w.Beat(context.Background())
	}
	if len(fs.breaks) != 1 {
		t.Fatalf("5xx 四连拍应只报一断流行: %d", len(fs.breaks))
	}
	if !strings.Contains(fs.breaks[0], "BTC-CHAIN-WATCH") || !strings.Contains(fs.breaks[0], "5xx连") {
		t.Fatalf("断流信号形失: %q", fs.breaks[0])
	}
	st.txsCode = 0 // 恢复（txsBody=[] 空页=无入金静默拍）
	w.Beat(context.Background())
	st.txsCode = 500
	for i := 0; i < 3; i++ {
		w.Beat(context.Background())
	}
	if len(fs.breaks) != 2 {
		t.Fatalf("恢复后再断三连拍应再报一行: %d", len(fs.breaks))
	}
}

// TestNon5xxSilent 验收锚③对照：404 读败=静默不报（不入 5xx 连击）。
func TestNon5xxSilent(t *testing.T) {
	st := &stub{txsBody: ``, txsCode: 404, tip: "200"}
	w, fs := newWatch(t, st)
	for i := 0; i < 5; i++ {
		w.Beat(context.Background())
	}
	if len(fs.breaks) != 0 || len(fs.notes) != 0 {
		t.Fatalf("非 5xx 读败应全静默: breaks=%d notes=%d", len(fs.breaks), len(fs.notes))
	}
}

// TestFallbackEndpoint 备端点径：主 500 备 200→拍成不入连击。
func TestFallbackEndpoint(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	}))
	defer bad.Close()
	good := httptest.NewServer((&stub{txsBody: `[]`, tip: "200"}).handler())
	defer good.Close()
	fs := newFakeStore()
	w := New(fs)
	w.eps = []string{bad.URL, good.URL}
	w.Beat(context.Background())
	if len(fs.breaks) != 0 {
		t.Fatalf("备端点成拍不应报断流: %v", fs.breaks)
	}
}

// TestDepositFailResume 半途败幂等：首行落账后次行败→下拍已见集
// 只补余行不重报首行（append-only 账面自见集续推）。
func TestDepositFailResume(t *testing.T) {
	txF2 := "f2" + strings.Repeat("7", 62) // 升序先落（bt 较小）
	txF1 := "f1" + strings.Repeat("6", 62)
	body := `[` + strings.Join([]string{
		txJSON(txF1, true, 100, 1700000000, WatchAddr, 100),
		txJSON(txF2, true, 90, 1699990000, WatchAddr, 200),
	}, ",") + `]`
	st := &stub{txsBody: body, tip: "200"}
	w, fs := newWatch(t, st)
	fs.failOnceTx = txF1 // f2 先落成、f1 败——半途断点
	w.Beat(context.Background())
	if len(fs.notes) != 1 || !strings.Contains(fs.notes[0], "txid="+txF2) {
		t.Fatalf("半途败应首行已落次行待续: %v", fs.notes)
	}
	w.Beat(context.Background())
	if len(fs.notes) != 2 {
		t.Fatalf("续拍应补齐两行: %d", len(fs.notes))
	}
	if strings.Count(strings.Join(fs.notes, "|"), "txid="+txF2) != 1 {
		t.Fatalf("已落行不应重报: %v", fs.notes)
	}
}
