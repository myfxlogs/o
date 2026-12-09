package ctx

import (
	"context"
	"fmt"
	"log"
	"time"
)

// macroshadow.go —— O-99178 影子窗审计：精确事实层（md_macro_event_ts）
// 对现行全天窗（md_macro_event event_date→macroEventGate 当日全天延开）
// 只读对照，upsert 落 md_macro_window_audit + ops_event 量表摘要（escPool
// 挂时）。语义钉死：本件只读不切执行——缓冲集 {30,60,120}min=spec 钦定
// 候选对照非政策主张；legacy_date=现行 ffDate ET 口径原样复算（同函数
// 同输入——对照的是「若今日走现行链」而非另造口径）；day_blocked=
// legacy_date 当日在 md_macro_event 实有行（现行闸真实会封否）。

var shadowBufs = []int{30, 60, 120}

// macroShadowAudit 一拍：窗内精确事件×三缓冲 upsert 最新判定+量表行。
// 败=上抛归 TickOnce 自报位（观测臂不拖采集臂——同 ProbeStale 律）。
func (r *Runner) macroShadowAudit(ctx context.Context) error {
	rows, err := r.pool.Query(ctx, `SELECT event_key,kind,title,event_ts,src_tz,src_date,src_time
		FROM md_macro_event_ts
		WHERE event_ts IS NOT NULL
		  AND event_ts > now() - interval '14 days'
		  AND event_ts < now() + interval '60 days'
		ORDER BY event_ts`)
	if err != nil {
		return err
	}
	type ev struct {
		key, kind, title, tz, sdate, stime string
		ts                                 time.Time
	}
	var evs []ev
	legacySet := map[time.Time]bool{}
	for rows.Next() {
		var e ev
		if err := rows.Scan(&e.key, &e.kind, &e.title, &e.ts, &e.tz, &e.sdate, &e.stime); err != nil {
			rows.Close()
			return err
		}
		evs = append(evs, e)
		if dt, ok := ffDate(e.sdate, e.stime); ok { // 现行链同函数同输入
			legacySet[time.Date(dt.Year(), dt.Month(), dt.Day(), 0, 0, 0, 0, time.UTC)] = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// 现行闸当日实有行集（day_blocked 实证——非假设）。
	blocked := map[time.Time]bool{}
	if len(legacySet) > 0 {
		ds := make([]time.Time, 0, len(legacySet))
		for d := range legacySet {
			ds = append(ds, d)
		}
		br, err := r.pool.Query(ctx, `SELECT event_date FROM md_macro_event
			WHERE event_date = ANY($1::date[])`, ds)
		if err != nil {
			return err
		}
		for br.Next() {
			var d time.Time
			if err := br.Scan(&d); err != nil {
				br.Close()
				return err
			}
			blocked[time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)] = true
		}
		br.Close()
		if err := br.Err(); err != nil {
			return err
		}
	}
	var dateOnly int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM md_macro_event_ts
		WHERE event_ts IS NULL AND received_ts > now() - interval '60 days'`).Scan(&dateOnly); err != nil {
		return err
	}
	freed := map[int]int{30: 0, 60: 0, 120: 0}
	for _, e := range evs {
		dt, ok := ffDate(e.sdate, e.stime)
		if !ok {
			continue // 现行链解析败=无 legacy_date 可对照——行跳不虚构
		}
		day := time.Date(dt.Year(), dt.Month(), dt.Day(), 0, 0, 0, 0, time.UTC)
		dayEnd := day.Add(24 * time.Hour)
		has := blocked[day]
		for _, b := range shadowBufs {
			buf := time.Duration(b) * time.Minute
			ws, we := e.ts.Add(-buf), e.ts.Add(buf)
			lo, hi := ws, we
			if day.After(lo) {
				lo = day
			}
			if dayEnd.Before(hi) {
				hi = dayEnd
			}
			ovMin := int(hi.Sub(lo).Minutes())
			if ovMin < 0 {
				ovMin = 0
			}
			// overlap=候选窗∩现行日封几何交；spill=候选窗在日封外分钟；
			// freed=现行封而候选窗外分钟（仅 day_blocked 实证时非零——
			// 当日无现行行=闸本就不封，无「多封」可量）。
			spill := 2*b - ovMin
			fr := 0
			if has {
				fr = 1440 - ovMin
				freed[b] += fr
			}
			if _, err := r.pool.Exec(ctx, `INSERT INTO md_macro_window_audit
				(event_key,buf_min,run_ts,kind,title,event_ts,src_tz,legacy_date,
				 day_blocked,win_start,win_end,overlap_min,freed_min,spill_min)
				VALUES($1,$2,now(),$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
				ON CONFLICT (event_key,buf_min) DO UPDATE SET
					run_ts=EXCLUDED.run_ts,kind=EXCLUDED.kind,title=EXCLUDED.title,
					event_ts=EXCLUDED.event_ts,src_tz=EXCLUDED.src_tz,
					legacy_date=EXCLUDED.legacy_date,day_blocked=EXCLUDED.day_blocked,
					win_start=EXCLUDED.win_start,win_end=EXCLUDED.win_end,
					overlap_min=EXCLUDED.overlap_min,freed_min=EXCLUDED.freed_min,
					spill_min=EXCLUDED.spill_min`,
				e.key, b, e.kind, e.title, e.ts, e.tz, day, has, ws, we,
				ovMin, fr, spill); err != nil {
				return err
			}
		}
	}
	if r.escPool != nil {
		note := fmt.Sprintf("v=%s events=%d bufs=%d days_blocked=%d dateonly=%d freed30=%d freed60=%d freed120=%d",
			time.Now().UTC().Format(time.RFC3339), len(evs), len(shadowBufs),
			len(blocked), dateOnly, freed[30], freed[60], freed[120])
		if _, err := r.escPool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('research/ctx','量表','macro_shadow_window',$1)`, note); err != nil {
			log.Printf("[ctx] 影子窗量表写败（表账仍在）: %v", err)
			r.rej.Inc("write_err")
		}
	}
	return nil
}
