// Package btcwatch —— BTC 挖矿入金链上盯（O-47513）：业主 f2pool 打款落
// 币安地址的链上公开证据链。esplora 公网 API 零凭据轮询（mempool.space
// 主/blockstream.info 备），滤 vout 含钉死地址的确认入金，txid 去重
// ——ops_event 自身即已见集（event='链上入金' 行 note 引 txid=，append-
// only 天然重启安全，零新表零游标漂移面）——落 seat=探测席 证据行。
// 本件只 detect+record：簿记归 binance venue 模块件另票，禁写
// fin_ledger/fin_cashflow 防双计；读败/无 tx=静默下拍不报假信号，
// esplora 5xx 连三拍→feed断更 信号行（探针自报活性，沿用既有喂断
// 事件面不另造词）。
package btcwatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"o/internal/platform/httpread"
)

const (
	// WatchAddr 业主钦定盯址（spec 单地址件——多地址需求另票，写死
	// beat 配置不走 app_config 免登记面）。
	WatchAddr = "138989htQ4NgRinsFX15mqb35XsbvpEDGV"

	beatInterval = 12 * time.Minute // spec 拍距 10-15min 中值（f2pool 起付额批打非高频）
	replayCap    = 50               // spec 回放上限——首拍历史全量 23 入金在帽内，超出按拍续推

	seat         = "探测席"
	eventDeposit = "链上入金"
	eventFeedBrk = "feed断更" // 沿用既有喂断事件面（探测席/hostmetrics 同词在产）
	ticket       = "O-47513"

	httpTimeout = 30 * time.Second
)

// defaultEndpoints esplora 兼容端点序（spec：mempool.space 主，
// blockstream.info 备用——全端点败才算本拍读败）。
var defaultEndpoints = []string{
	"https://mempool.space",
	"https://blockstream.info",
}

// deposit 一笔确认入金（该 tx 全部 vout 付盯址的 sats 合计）。
type deposit struct {
	txid      string
	sat       int64
	blockTime int64 // unix 秒（status.block_time——链上事实非本地钟）
	blockH    int64 // status.block_height（conf 计算源）
}

// esploraTx esplora /txs 行解面（只取用字段——载荷其余不建模）。
type esploraTx struct {
	Txid   string `json:"txid"`
	Status struct {
		Confirmed   bool  `json:"confirmed"`
		BlockHeight int64 `json:"block_height"`
		BlockTime   int64 `json:"block_time"`
	} `json:"status"`
	Vout []struct {
		ScriptPubKeyAddress string `json:"scriptpubkey_address"`
		Value               int64  `json:"value"`
	} `json:"vout"`
}

// apiErr 端点全败错——saw5xx=任一端点回 5xx（断流信号计数判据：
// 5xx=esplora 侧病证；DNS/超时=本地链路病不入 5xx 连击）。
type apiErr struct {
	saw5xx bool
	err    error
}

func (e *apiErr) Error() string { return e.err.Error() }
func (e *apiErr) Unwrap() error { return e.err }

// Watcher 链上盯拍件——store=ops_event 证据面（生产=SG roster 池适配）。
type Watcher struct {
	store   Store
	hc      *http.Client
	eps     []string
	addr    string
	fail5xx int  // 连续 5xx 拍计（成功拍/非 5xx 败拍清零）
	deadSig bool // 断流信号已发旗——恢复后清零使下轮断流可再报
}

// New 装配（store 须非 nil——证据面无落点的盯=空转件，守位判空归
// 装配侧：PGStore nil 即不装）。
func New(store Store) *Watcher {
	return &Watcher{
		store: store,
		hc:    &http.Client{Timeout: httpTimeout},
		eps:   defaultEndpoints,
		addr:  WatchAddr,
	}
}

// Run 拍环（起即首拍消盲区——不等首 tick；拍败 WARN 让位下拍续试
// 不拖死采集主进程，errc 只收终身错=本件无终身错径恒不发）。
func (w *Watcher) Run(ctx context.Context, _ chan<- error) {
	w.Beat(ctx)
	t := time.NewTicker(beatInterval) // sched-exempt-ok：spec 钉拍距 10-15min
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.Beat(ctx)
		}
	}
}

// Beat 单拍：取链上 txs→滤确认入金→ops_event 已见集去重→逐行落证。
// 全步幂等——半途败下拍重来，已落行经已见集自然跳过不重报。
func (w *Watcher) Beat(ctx context.Context) {
	txs, err := w.fetchTxs(ctx)
	if err != nil {
		w.noteFetchFail(ctx, err)
		return
	}
	w.fail5xx, w.deadSig = 0, false
	deps := filterDeposits(txs, w.addr)
	if len(deps) == 0 {
		return // 地址未见 tx/全未确认=静默（spec：不报假信号）
	}
	seen, err := w.store.SeenTxids(ctx)
	if err != nil {
		log.Printf("WARN [btcw] 已见集读败本拍让位: %v", err)
		return
	}
	fresh := freshDeposits(deps, seen)
	if len(fresh) == 0 {
		return
	}
	tip, err := w.fetchTip(ctx)
	if err != nil {
		w.noteFetchFail(ctx, err) // tip 端点同 esplora 病域——5xx 连击同计
		return
	}
	for _, d := range fresh {
		conf := tip - d.blockH + 1
		if conf < 1 {
			log.Printf("WARN [btcw] txid=%s conf=%d 非正——块高倒挂不落行", d.txid, conf)
			continue
		}
		note := fmt.Sprintf("btc_addr=%s txid=%s sat=%d btc=%.8f conf_at=%s owner_share_x3=1 conf=%d",
			w.addr, d.txid, d.sat, float64(d.sat)/1e8,
			time.Unix(d.blockTime, 0).UTC().Format(time.RFC3339), conf)
		if err := w.store.ReportDeposit(ctx, note); err != nil {
			log.Printf("WARN [btcw] 证据行落账败——本拍余量下拍续（已落行经已见集去重）: %v", err)
			return
		}
	}
}

// fetchTxs 拉地址 tx 全页（esplora /txs 新→旧序——新入金恒在首页，
// 回放帽 50 行内首屏已足；超页史料非本件义务）。
func (w *Watcher) fetchTxs(ctx context.Context) ([]esploraTx, error) {
	body, err := w.get(ctx, "/api/address/"+w.addr+"/txs")
	if err != nil {
		return nil, err
	}
	var txs []esploraTx
	if err := json.Unmarshal(body, &txs); err != nil {
		return nil, fmt.Errorf("esplora txs 解析败: %w", err)
	}
	return txs, nil
}

// fetchTip 链尖高（conf=tip-block_height+1 计算源——仅有新入金待落时取）。
func (w *Watcher) fetchTip(ctx context.Context) (int64, error) {
	body, err := w.get(ctx, "/api/blocks/tip/height")
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(body)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("esplora tip 解析败: %w", err)
	}
	return n, nil
}

// get 端点序试读（任一端点 200 即返；全败返 apiErr——saw5xx 聚合
// 全端点 5xx 痕）。
func (w *Watcher) get(ctx context.Context, path string) ([]byte, error) {
	var saw5xx bool
	var lastErr error
	for _, base := range w.eps {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
		if err != nil {
			lastErr = err
			continue
		}
		resp, err := w.hc.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode == http.StatusOK {
			b, rerr := httpread.Body(resp.Body, httpread.PublicCap)
			resp.Body.Close()
			if rerr != nil {
				lastErr = rerr
				continue
			}
			return b, nil
		}
		resp.Body.Close()
		lastErr = fmt.Errorf("esplora %s %s: status %d", base, path, resp.StatusCode)
		if resp.StatusCode >= 500 && resp.StatusCode < 600 {
			saw5xx = true
		}
	}
	if lastErr == nil {
		lastErr = errors.New("esplora 端点集空")
	}
	return nil, &apiErr{saw5xx: saw5xx, err: lastErr}
}

// noteFetchFail 读败记拍：5xx 连击计数，三连拍且未报→feed断更 信号行
// （探针自报活性）；非 5xx 败/网络病=静默清零不入连击。≥3 判定——
// 信号落账败不置旗时下拍续试仍在三连击域可再报。
func (w *Watcher) noteFetchFail(ctx context.Context, err error) {
	var ae *apiErr
	saw5xx := errors.As(err, &ae) && ae.saw5xx
	if !saw5xx {
		w.fail5xx = 0
		return
	}
	w.fail5xx++
	if w.fail5xx < 3 || w.deadSig {
		return
	}
	w.deadSig = true
	note := fmt.Sprintf("BTC-CHAIN-WATCH 源=%s 5xx连%d拍——链上盯证据面断流（探针自报活性，恢复自清零重报）",
		strings.Join(w.eps, "+"), w.fail5xx)
	if rerr := w.store.ReportFeedBreak(ctx, note); rerr != nil {
		log.Printf("WARN [btcw] 断流信号落账败: %v", rerr)
		w.deadSig = false // 落账败不置旗——下拍续试仍三连击域
	}
}

// filterDeposits 滤确认入金：status.confirmed 且 vout 含盯址（vout 全
// 付盯址 sats 合计——同 tx 多 vout 付盯址并账一行）。未确认不取——
// spec 口径 confirmed only，RBF 替换/掉块 tx 永不入证。
func filterDeposits(txs []esploraTx, addr string) []deposit {
	var out []deposit
	for _, t := range txs {
		if !t.Status.Confirmed {
			continue
		}
		var sat int64
		for _, v := range t.Vout {
			if v.ScriptPubKeyAddress == addr {
				sat += v.Value
			}
		}
		if sat > 0 {
			out = append(out, deposit{txid: t.Txid, sat: sat,
				blockTime: t.Status.BlockTime, blockH: t.Status.BlockHeight})
		}
	}
	return out
}

// freshDeposits 已见集差集——块时升序（回放按时间序推）+txid 定序
// +回放帽截头（spec 防刷屏——超帽余量下拍续推非丢）。
func freshDeposits(deps []deposit, seen map[string]struct{}) []deposit {
	var out []deposit
	for _, d := range deps {
		if _, ok := seen[d.txid]; !ok {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].blockTime != out[j].blockTime {
			return out[i].blockTime < out[j].blockTime
		}
		return out[i].txid < out[j].txid
	})
	if len(out) > replayCap {
		out = out[:replayCap]
	}
	return out
}
