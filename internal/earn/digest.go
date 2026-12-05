// digest.go —— O-69400 件②决策上下文公开制（earn 首刀形态）：
// 经济 worker 拍聚合窗——静默从此可读。三态机读判词：
//
//	action=窗内钱动 / action_fail=试了但败（活性在损）/
//	warrant=有据饥饿（让位因全在正当集）/ starved=有条件无行动=功能死
//	（证据链断——判据面本身病；件③ census func 判据消费面）。
//
// 落 ops_event 量表 ticket=earn_sweep，≥1h 聚合（spec 钉低频防 O-69600
// 经济学自相矛盾——逐拍落行=新噪声源）。形态一般化=契约即形：任一
// 经济器官产出同构 JSON 帧+登记册 func_ticket 即入功能活性判读。
//
// 并发形：scan() 回调在 ListenLoop fn 同步串行一拍；afterMove 走
// w.mu 持锁执行径——dg 独立锁防跨径竞。
package earn

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"strings"
	"time"
)

const (
	earnDigestTicket = "earn_sweep" // census func_ticket 锚——勿改名
	digestEvery      = time.Hour    // spec ≥1h 聚合下限
	digestCap        = 256          // skips map 防爆顶（溢出折叠 _other）
)

// dgExplicitKeys 显式 dgSkip 记账的闸键——rej 快照差分时排除（显式名
// 带语义前缀如 intent:* / below_line:*，不混入裸键计数）。
type dgKeySet map[string]bool

var dgExplicitKeys = dgKeySet{
	"auto_purchase_off": true, "missing_param": true,
	"sweep_intent_exempt": true, "sweep_skip_inflight": true,
	"sweep_busy": true, "sweep_backoff": true,
	"sweep_collateral_reserve": true, "idle_missing": true,
	"idle_fund_missing": true, "cover_read_fail": true,
}

// dgWarrantSkips 有据饥饿正当集——让位因全在册=钱确无可扫对象
// （阈下/配置关/在途/保底/意向豁免/残币处置/退避自保护）。
// 集外一律按故障计（fail 侧——新键默认可见不静默吞）。
var dgWarrantSkips = dgKeySet{
	"auto_purchase_off": true, "below_line:threshold": true,
	"below_line:position_cover": true, "below_line:collateral_reserve": true,
	"sweep_skip_inflight": true, "sweep_busy": true, "sweep_backoff": true,
	"sweep_collateral_reserve": true, "reserve_topup_cooldown": true,
	"residual_exempted": true, "custody_marked": true,
	"intent:redeem_inflight": true, "intent:margin_loan_open": true,
	"intent:venue_liability": true, "intent:collateral_reserve_key_missing": true,
	"intent:collateral_reserve": true, // avail<floor=担保物不足有据豁免
}

// dgAttemptKeys 行动尝试键族——窗内差分>0=试了但可能败（action_fail
// 原料；deposit_failed 等已在 skips 差分内，此处单列计数）。
var dgAttemptKeys = []string{
	"deposit_failed", "transfer_ambiguous", "compensation_failed", "transfer_rejected",
}

// econWin 拍聚合窗。idle/fund/thr 记末次读值（NaN=未读到——JSON 落 null）。
type econWin struct {
	start    time.Time
	beats    int
	moves    int
	aboveThr int
	skips    map[string]int
	idle     float64
	fund     float64
	thr      float64
	rejBase  map[string]int64
}

func newEconWin(rejBase map[string]int64) econWin {
	return econWin{
		start: time.Now(), skips: map[string]int{},
		idle: math.NaN(), fund: math.NaN(), thr: math.NaN(), rejBase: rejBase,
	}
}

// econDigest 机读帧——note 整体 JSON（btc_disp_compare 先例同形）。
type econDigest struct {
	V        int            `json:"v"`
	WindowS  int            `json:"window_s"`
	Beats    int            `json:"beats"`
	Moves    int            `json:"moves"`
	Attempts int            `json:"attempts"`
	AboveThr int            `json:"above_thr"`
	Idle     *float64       `json:"idle"`
	Thr      *float64       `json:"thr"`
	FundIdle *float64       `json:"fund_idle"`
	Verdict  string         `json:"verdict"`
	Skips    map[string]int `json:"skips"`
}

// dgEnsure 窗惰初始化（测试面直构 Worker 亦安全）。
func (w *Worker) dgEnsure() {
	if w.dg.start.IsZero() {
		w.dg = newEconWin(w.rej.Snapshot())
	}
}

// dgBeat 扫拍计数+到窗冲刷。scan() 串行单飞——锁内只动计数。
func (w *Worker) dgBeat() {
	w.dgMu.Lock()
	w.dgEnsure()
	w.dg.beats++
	due := time.Since(w.dg.start) >= digestEvery
	w.dgMu.Unlock()
	if due {
		w.dgFlush(context.Background())
	}
}

// dgSkip 让位/故障显式记账——reason 归一化：去空白后缀、
// intent:* 动态尾（redeem_inflight:3）剥计数、collateral_reserve:avail=..
// 截到名词。归一后超 digestCap 折叠 _other 防 map 爆。
func (w *Worker) dgSkip(reason string) {
	name := dgNormReason(reason)
	w.dgMu.Lock()
	w.dgEnsure()
	if len(w.dg.skips) >= digestCap {
		if _, ok := w.dg.skips["_other"]; !ok {
			w.dg.skips["_other"] = 0
		}
		w.dg.skips["_other"]++
	} else {
		w.dg.skips[name]++
	}
	w.dgMu.Unlock()
}

// dgNormReason 归一化让位因名（机读键——自由文本不入 skips map）。
// 豁免因是闭集——动态尾（:N 计数 / :avail=..floor=.. 值对）先按前缀
// 归 canon 再剥 :<digits> 尾；未列前缀走通用剥尾。
func dgNormReason(reason string) string {
	s := strings.TrimSpace(reason)
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		s = s[:i]
	}
	// intent: 前缀剥出——动态尾归一作用于内层因名再拼回。
	prefix := ""
	inner := s
	if strings.HasPrefix(s, "intent:") {
		prefix, inner = "intent:", s[len("intent:"):]
	}
	for _, p := range []string{"collateral_reserve:", "redeem_inflight:"} {
		if strings.HasPrefix(inner, p) {
			inner = strings.TrimSuffix(p, ":")
			break
		}
	}
	if i := strings.IndexAny(inner, "=<"); i >= 0 {
		inner = inner[:i]
	}
	for {
		i := strings.LastIndex(inner, ":")
		if i < 0 {
			break
		}
		tail := inner[i+1:]
		if tail == "" || strings.Trim(tail, "0123456789") != "" {
			break
		}
		inner = inner[:i]
	}
	s = prefix + inner
	if len(s) > 48 {
		s = s[:48]
	}
	return s
}

// dgObserve 闲资读值快照（末次值——NaN 入参=该段未读到不覆盖）。
func (w *Worker) dgObserve(idle, fund, thr float64) {
	w.dgMu.Lock()
	w.dgEnsure()
	w.dg.idle, w.dg.fund, w.dg.thr = idle, fund, thr
	w.dgMu.Unlock()
}

// dgAboveThr 本拍 sweepable>thr（有条件无行动判定原料——过阈后
// 只剩 backoff/busy/动钱三出口）。
func (w *Worker) dgAboveThr() {
	w.dgMu.Lock()
	w.dgEnsure()
	w.dg.aboveThr++
	w.dgMu.Unlock()
}

// dgMove 钱动一拍（afterMove 全径共用——redeem/sweep/residual 同计）。
func (w *Worker) dgMove() {
	w.dgMu.Lock()
	w.dgEnsure()
	w.dg.moves++
	w.dgMu.Unlock()
}

// dgFlush 到窗聚合→判词→落 ops_event 量表行→窗重置（写败也重置——
// 窗界防无限膨胀，写败由 rej write_err 差分显形）。
func (w *Worker) dgFlush(ctx context.Context) {
	w.dgMu.Lock()
	win := w.dg
	w.dg = newEconWin(w.rej.Snapshot())
	w.dgMu.Unlock()
	if win.beats == 0 {
		return // 空窗不落行（启动间隙/测试面）
	}
	// skips = 显式记账 + rej 快照差分（显式键集排除——裸键名不混
	// intent:*/below_line:* 语义前缀）。
	skips := make(map[string]int, len(win.skips)+16)
	for k, v := range win.skips {
		skips[k] = v
	}
	cur := w.rej.Snapshot()
	for k, v := range cur {
		name := strings.TrimPrefix(k, "earn/")
		if dgExplicitKeys[name] {
			continue
		}
		if d := int(v - win.rejBase[k]); d > 0 {
			if _, ok := skips[name]; !ok && len(skips) >= digestCap {
				skips["_other"] += d
				continue
			}
			skips[name] += d
		}
	}
	attempts := 0
	for _, k := range dgAttemptKeys {
		if d := int(cur["earn/"+k] - win.rejBase["earn/"+k]); d > 0 {
			attempts += d
		}
	}
	d := econDigest{
		V: 1, WindowS: int(time.Since(win.start).Seconds()), Beats: win.beats,
		Moves: win.moves, Attempts: attempts, AboveThr: win.aboveThr,
		Idle: f64p(win.idle), Thr: f64p(win.thr), FundIdle: f64p(win.fund),
		Verdict: dgVerdict(win, attempts, skips), Skips: skips,
	}
	note, err := json.Marshal(d)
	if err != nil {
		return
	}
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('配管','量表',$1,$2)`,
		earnDigestTicket, string(note)); err != nil {
		log.Printf("[earn] digest 落行败: %v", err)
	}
}

// dgVerdict 三态机读判词（纯函数——digest_test 锚）。
// action=窗内钱动；action_fail=过阈有拍但零动零成（退避/忙锁——活性在损）；
// warrant=有据饥饿（无过阈拍且让位因全正当集）；starved=其余=功能死
// （判据面病/读面断——搏动在而功能证据链断，census func 判据消费）。
func dgVerdict(win econWin, attempts int, skips map[string]int) string {
	if win.moves > 0 {
		return "action"
	}
	if attempts > 0 {
		return "action_fail"
	}
	if win.aboveThr > 0 {
		return "action_fail" // 过阈拍无一动钱——只剩退避/忙锁出口=活性在损
	}
	// 无过阈拍：功能证据=有据饥饿判定本身（warrant skips 在场=器官
	// 产出了有效判据——spec 式「行动在∨有据饥饿在」）。starved=零
	// 正当让位且有断链故障（读面断/写败/契约破——判据面本身病）。
	// 混合窗=warrant 主导（故障细节留 skips JSON 给人读，不判死——
	// 副轨病不拖死主功能判读，同 census 不掩盖机械死因律反向同）。
	warrant, fault := false, false
	for name, n := range skips {
		if n <= 0 {
			continue
		}
		if dgWarrantSkips[name] {
			warrant = true
		} else {
			fault = true // 集外名（含 _other 折叠桶）=可见侧故障
		}
	}
	if fault && !warrant {
		return "starved"
	}
	return "warrant"
}

// f64p NaN→nil（JSON 落 null 非 NaN 非法值）。
func f64p(v float64) *float64 {
	if math.IsNaN(v) {
		return nil
	}
	return &v
}
