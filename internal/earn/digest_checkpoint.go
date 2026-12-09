// digest_checkpoint.go —— earn digest 窗跨重启持久化（O-81410）。
package earn

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"strings"
	"time"
)

type econWinState struct {
	Start    time.Time      `json:"start"`
	Beats    int            `json:"beats"`
	Moves    int            `json:"moves"`
	AboveThr int            `json:"above_thr"`
	Attempts int            `json:"attempts"`
	Skips    map[string]int `json:"skips"`
	Idle     *float64       `json:"idle"`
	Fund     *float64       `json:"fund"`
	Thr      *float64       `json:"thr"`
}

func (w *Worker) dgSnapshot() econWin {
	w.dgMu.Lock()
	defer w.dgMu.Unlock()
	win := w.dg
	win.skips = make(map[string]int, len(w.dg.skips))
	for k, v := range w.dg.skips {
		win.skips[k] = v
	}
	return win
}

func (w *Worker) dgFoldRejLocked() {
	cur := w.rej.Snapshot()
	if w.dg.rejBase == nil {
		w.dg.rejBase = map[string]int64{}
	}
	for k, v := range cur {
		name := strings.TrimPrefix(k, "earn/")
		if dgExplicitKeys[name] {
			continue
		}
		if d := int(v - w.dg.rejBase[k]); d > 0 {
			if _, ok := w.dg.skips[name]; !ok && len(w.dg.skips) >= digestCap {
				w.dg.skips["_other"] += d
			} else {
				w.dg.skips[name] += d
			}
			for _, ak := range dgAttemptKeys {
				if name == ak {
					w.dg.attempts += d
					break
				}
			}
		}
	}
	w.dg.rejBase = cur
}

func (w *Worker) dgCheckpoint(ctx context.Context, win econWin) {
	if w.pool == nil || win.start.IsZero() {
		return
	}
	skips := make(map[string]int, len(win.skips))
	for k, v := range win.skips {
		skips[k] = v
	}
	st := econWinState{Start: win.start, Beats: win.beats, Moves: win.moves,
		AboveThr: win.aboveThr, Attempts: win.attempts, Skips: skips,
		Idle: f64p(win.idle), Fund: f64p(win.fund), Thr: f64p(win.thr)}
	b, err := json.Marshal(st)
	if err != nil {
		return
	}
	if _, err := w.pool.Exec(ctx, `INSERT INTO fin_econ_digest_state(organ,ticket,state,updated_at)
		VALUES('earn',$1,$2::jsonb,now())
		ON CONFLICT (organ,ticket) DO UPDATE SET state=EXCLUDED.state,updated_at=now()`,
		earnDigestTicket, string(b)); err != nil {
		log.Printf("[earn] digest checkpoint 落行败: %v", err)
	}
}

func (w *Worker) dgRestore(ctx context.Context) bool {
	if w.pool == nil {
		return false
	}
	var raw []byte
	if err := w.pool.QueryRow(ctx, `SELECT state FROM fin_econ_digest_state
		WHERE organ='earn' AND ticket=$1`, earnDigestTicket).Scan(&raw); err != nil {
		return false
	}
	var st econWinState
	if err := json.Unmarshal(raw, &st); err != nil || st.Start.IsZero() {
		return false
	}
	w.dgMu.Lock()
	w.dg = econWin{start: st.Start, beats: st.Beats, moves: st.Moves,
		aboveThr: st.AboveThr, attempts: st.Attempts,
		skips: map[string]int{}, idle: math.NaN(), fund: math.NaN(), thr: math.NaN(),
		rejBase: w.rej.Snapshot()}
	if st.Idle != nil {
		w.dg.idle = *st.Idle
	}
	if st.Fund != nil {
		w.dg.fund = *st.Fund
	}
	if st.Thr != nil {
		w.dg.thr = *st.Thr
	}
	for k, v := range st.Skips {
		w.dg.skips[k] = v
	}
	w.dgMu.Unlock()
	return true
}
