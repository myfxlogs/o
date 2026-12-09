package ctx

import (
	"context"
	"log"
	"strings"
	"time"
)

// —— O-99178 精确时刻影子层（md_macro_event_ts——加法件，现行日粒度
// 写径/宏观闸零改）。feed 时区实证=UTC 非 ET（锚：CPI 1:30pm=8:30am ET、
// FOMC 7:00/7:30pm=14:00/14:30 ET、BOC 2:45pm=9:45am ET、RBA 3:30am=
// 2:30pm 悉尼 AEDT、JPY GDP 11:50pm=8:50am JST 次日——全谱一致 UTC）；
// 现行 ffDate 仍按 ET 解（gate 语义冻结不动），影子层按真源记 UTC——
// 两口径并存差异即影子窗审计的量化对象，非本票修正对象。

// ffEventTSUTC 源日期+源时刻→UTC timestamptz；无时刻/解析败=nil（如实
// 不伪造——All Day/Tentative/空/异形时刻一律 NULL 由调用方落标记列）。
func ffEventTSUTC(d, t string) *time.Time {
	base, err := time.Parse("01-02-2006", d)
	if err != nil {
		return nil
	}
	t = strings.TrimSpace(strings.ToLower(t))
	if t == "" || t == "all day" || t == "tentative" {
		return nil
	}
	tm, err := time.Parse("3:04pm", t)
	if err != nil {
		return nil
	}
	ts := time.Date(base.Year(), base.Month(), base.Day(),
		tm.Hour(), tm.Minute(), 0, 0, time.UTC)
	return &ts
}

// macroEventTSKey 稳定 dedupe 键——url slug（末段）+源日期+源时刻归一；
// slug 空退 title 归一（FF url 理论恒在，空=如实降级不互撞）。
func macroEventTSKey(e ffEvent) string {
	id := e.URL
	if i := strings.LastIndex(id, "/"); i >= 0 {
		id = id[i+1:]
	}
	if id == "" {
		id = strings.ToLower(strings.Join(strings.Fields(e.Title), "-"))
	}
	return "ffcal|" + id + "|" + e.Date + "|" +
		strings.ToLower(strings.TrimSpace(e.T))
}

// writeMacroEventTS 精确事实行 upsert（败=rej+log 不拖拍——影子层加法件，
// 不让闸径存量写因影子层故障连坐）。
func (r *Runner) writeMacroEventTS(c context.Context, e ffEvent, kind string) {
	ts := ffEventTSUTC(e.Date, e.T)
	var tsArg any
	if ts != nil {
		tsArg = *ts
	}
	if _, err := r.pool.Exec(c, `INSERT INTO md_macro_event_ts
		(event_key,kind,title,ccy,impact,src_date,src_time,src_tz,event_ts,source)
		VALUES($1,$2,$3,$4,$5,$6,$7,'UTC',$8,'ffcal')
		ON CONFLICT (event_key) DO UPDATE SET kind=EXCLUDED.kind,
			title=EXCLUDED.title,ccy=EXCLUDED.ccy,impact=EXCLUDED.impact,
			src_date=EXCLUDED.src_date,src_time=EXCLUDED.src_time,
			event_ts=EXCLUDED.event_ts,received_ts=now()`,
		macroEventTSKey(e), kind, e.Title, e.CCY, e.Impact,
		e.Date, strings.TrimSpace(e.T), tsArg); err != nil {
		log.Printf("[ctx] ffcal 精确层写败（影子件不连坐）: %v", err)
		r.rej.Inc("write_err")
	}
}
