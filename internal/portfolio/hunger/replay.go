// replay.go —— 历史单复盘器（O-70780——教训矿工同族慢拍器官）：
// 定期回放窗内已平仓位，对照开仓原因（O-70600R reason writepath 产物）
// +平仓事由（fin_guard_close trigger_kind）+盈亏归集（fin_pnl_net
// position_ref）三件证据判决策对错，判错/账疑聚类落 fin_eng_lesson
// pending 进既有裁定流；每拍落 ops_event「复盘」行=自主≠无账。
// 判据纪律：只判机械可证错（名义止盈实亏/止损超带/强平带损/对冲腿
// 归因失对/事由双缺），设计内亏损（stop 按带止损en）判 ok 不冤案；
// 演练单（simdrill:*）与无盈亏归集仓只计覆盖不判罪。
package hunger

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	replayWindowDays = 30                                                   // 票面钦定回放窗（滚动 30d——每拍重扫全窗幂等）
	replayForcedSet  = "strategy_retired,strategy_degraded,dd_30d,max_hold" // 外部强平事由集（guard/lifecycle 杀仓非策略自决）
)

// replayRow 复盘原料行（单仓三件证据合一）。
type replayRow struct {
	PositionID  int64
	Template    string
	Direction   string
	InstID      string
	NotionalUSD float64
	OpenedAt    time.Time
	ClosedAt    time.Time
	OpenReason  string
	TriggerKind string
	NetUSD      float64
	PnlRows     int
	SpotBuys    int
	SpotSells   int
}

// ReplayReport 复盘报告（机读面——环级日志/测试断言/复盘行载荷共用）。
type ReplayReport struct {
	WindowDays int
	Closed     int // 窗内已平仓数（全量含演练）
	Drill      int // 演练单数（simdrill:*——不入判）
	Judged     int // 可判数（非演练∧有盈亏归集）
	NoPnl      int // 盈亏归集缺位数（含 dcd 类正常结算径——只计覆盖）
	Verdicts   map[string]int
	Wrongish   []replayVerdict // 判错+账疑仓明细（复盘行/教训载荷证据面）
	Lessons    []int64         // 本拍起草 pending id 列
}

// replayScan 窗内已平仓位三件证据合扫（position×open exec×strategy×
// guard_close×pnl_net 聚合——单查询防半成品判读）。
func (s *Sensor) replayScan(ctx context.Context) ([]replayRow, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.id, COALESCE(st.template_ref,''), COALESCE(st.direction,''),
		       p.inst_id, p.notional_usd, p.opened_at, p.closed_at,
		       oe.reason_code, COALESCE(gc.trigger_kind,''),
		       COALESCE(pl.net,0), COALESCE(pl.rows,0),
		       COALESCE(pl.spot_buys,0), COALESCE(pl.spot_sells,0)
		FROM fin_position p
		JOIN fin_execution oe ON oe.id=p.execution_id
		LEFT JOIN fin_strategy st ON st.id=p.strategy_ref
		LEFT JOIN fin_guard_close gc ON gc.position_id=p.id
		LEFT JOIN LATERAL (
			SELECT sum(n.amount) net, count(*) rows,
			       count(*) FILTER (WHERE n.kind='spot_buy') spot_buys,
			       count(*) FILTER (WHERE n.kind='spot_sell') spot_sells
			FROM fin_pnl_net n WHERE n.position_ref=p.id
		) pl ON true
		WHERE p.state='closed' AND p.closed_at > now() - make_interval(days=>$1)
		ORDER BY p.id`, replayWindowDays)
	if err != nil {
		return nil, fmt.Errorf("复盘扫窗: %w", err)
	}
	defer rows.Close()
	var out []replayRow
	for rows.Next() {
		var r replayRow
		var notional float64
		if err := rows.Scan(&r.PositionID, &r.Template, &r.Direction, &r.InstID,
			&notional, &r.OpenedAt, &r.ClosedAt, &r.OpenReason, &r.TriggerKind,
			&r.NetUSD, &r.PnlRows, &r.SpotBuys, &r.SpotSells); err != nil {
			return nil, fmt.Errorf("复盘行扫读: %w", err)
		}
		r.NotionalUSD = notional
		out = append(out, r)
	}
	return out, rows.Err()
}

// ReplayOrders 复盘一拍：扫窗→判词→聚类起草 pending→复盘行留账。
// 返回报告（环级日志面——零仓零产即零行，沉默律同 minerTick）。
func (s *Sensor) ReplayOrders(ctx context.Context) (*ReplayReport, error) {
	stopFrac := 0.0
	if v, err := s.cfg.GetFloat("lifecycle.dir.stop_frac"); err == nil && v > 0 {
		stopFrac = v
	} // 键缺/坏=止损带判据停摆（余判据照跑——认知面降级不 fail-closed 拖全拍）

	rows, err := s.replayScan(ctx)
	if err != nil {
		return nil, err
	}
	rep := &ReplayReport{WindowDays: replayWindowDays,
		Verdicts: map[string]int{}}
	// 判词聚类（verdict×template 签名——同病灶异仓聚一案）。
	type cluster struct {
		verdict string
		tmpl    string
		rows    []replayVerdict
	}
	clusters := map[string]*cluster{}
	for _, r := range rows {
		rep.Closed++
		v := judgeReplay(r, stopFrac)
		rep.Verdicts[v.Verdict]++
		if v.Verdict == "drill" {
			rep.Drill++
			continue
		}
		if v.Verdict == "no_pnl" {
			rep.NoPnl++
			continue
		}
		rep.Judged++
		if !replayLessonWorthy(v.Verdict) {
			continue
		}
		rep.Wrongish = append(rep.Wrongish, v)
		tmpl := v.Template
		if tmpl == "" {
			tmpl = "<no-template>"
		}
		key := v.Verdict + "|" + tmpl
		c := clusters[key]
		if c == nil {
			c = &cluster{verdict: v.Verdict, tmpl: tmpl}
			clusters[key] = c
		}
		c.rows = append(c.rows, v)
	}
	// 定排（成员数 desc→签名 asc——日额截断面可复现同 miner 律）。
	var keys []string
	for k := range clusters {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := clusters[keys[i]], clusters[keys[j]]
		if len(a.rows) != len(b.rows) {
			return len(a.rows) > len(b.rows)
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		c := clusters[k]
		ok, err := s.minerCapLeft(ctx)
		if err != nil {
			return rep, err
		}
		if !ok {
			break // 日额闸截断——与矿工共享 fin_eng_lesson 日预算
		}
		sig := fmt.Sprintf("replay:%s:%s", c.verdict, c.tmpl)
		dup, err := s.minerDup(ctx, sig)
		if err != nil {
			return rep, err
		}
		if dup {
			continue
		}
		id, err := s.replayDraft(ctx, c.verdict, c.tmpl, c.rows)
		if err != nil {
			return rep, err
		}
		rep.Lessons = append(rep.Lessons, id)
	}
	if err := s.replayLedger(ctx, rep); err != nil {
		return rep, err
	}
	return rep, nil
}

// replayDraft 判错簇→fin_eng_lesson pending（矿工载荷同构扩展——
// signature=verdict×template 签名；numbers 载窗/判词/对照/仓证据列）。
func (s *Sensor) replayDraft(ctx context.Context, verdict, tmpl string,
	rows []replayVerdict) (int64, error) {
	type ev struct {
		PositionID  int64   `json:"position_id"`
		InstID      string  `json:"inst_id"`
		TriggerKind string  `json:"trigger_kind"`
		NetUSD      float64 `json:"net_usd"`
		NetPct      float64 `json:"net_pct"`
		HeldMin     float64 `json:"held_min"`
		Counter     string  `json:"counterfactual"`
	}
	evs := make([]ev, 0, len(rows))
	for _, v := range rows {
		evs = append(evs, ev{v.PositionID, v.InstID, v.TriggerKind,
			v.NetUSD, v.NetPct, v.HeldMin, replayCounterfactual(v)})
	}
	sig := fmt.Sprintf("replay:%s:%s", verdict, tmpl)
	payload := map[string]any{
		"window_days":    replayWindowDays,
		"verdict":        verdict,
		"template":       tmpl,
		"counterfactual": replayCounterfactual(rows[0]),
		"positions":      evs,
		"scenes":         sigScenes(sig),
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("复盘载荷序列化: %w", err)
	}
	var id int64
	err = s.pool.QueryRow(ctx, `INSERT INTO fin_eng_lesson(signature,cluster_n,verify_state,numbers)
		VALUES($1,$2,'ai_evaluated',$3::jsonb) RETURNING id`,
		sig, len(rows), b).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("复盘 pending 落库 signature=%s: %w", sig, err)
	}
	return id, nil
}

// replayLedger 复盘行留账（ops_event event='复盘'——非相位词矩阵外
// 自然放行；note 载窗/覆盖/判词分布/起草 id 列+首例对照——自主≠无账）。
func (s *Sensor) replayLedger(ctx context.Context, rep *ReplayReport) error {
	var verdicts []string
	for k, n := range rep.Verdicts {
		verdicts = append(verdicts, fmt.Sprintf("%s=%d", k, n))
	}
	sort.Strings(verdicts)
	note := fmt.Sprintf("窗=%dd 已平=%d 演练=%d 可判=%d 无账=%d 判词[%s]",
		rep.WindowDays, rep.Closed, rep.Drill, rep.Judged, rep.NoPnl,
		strings.Join(verdicts, ","))
	if len(rep.Lessons) > 0 {
		var ids []string
		for _, id := range rep.Lessons {
			ids = append(ids, fmt.Sprintf("%d", id))
		}
		note += " 教训pending#" + strings.Join(ids, ",")
	}
	if len(rep.Wrongish) > 0 {
		w := rep.Wrongish[0]
		note += fmt.Sprintf(" 首例=%s/%s net=%.2f 对照=%s",
			w.Verdict, w.InstID, w.NetUSD, replayCounterfactual(w))
		if rs := []rune(note); len(rs) > 500 {
			note = string(rs[:500]) + "…"
		}
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES($1,'复盘',$2,$3)`,
		hungerSeat, "", note)
	if err != nil {
		return fmt.Errorf("复盘留账行: %w", err)
	}
	return nil
}
