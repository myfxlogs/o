package ctx

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-99178 锚①：ffcal High 宏观事件双写精确层——同日多场共存不互覆
// （FOMC 四行同 src_date 异 slug/时刻=四键四行）；event_ts=UTC 真源时刻
// （feed 实测 UTC——CPI 1:30pm=8:30am ET 锚族），src_tz/src_date/src_time
// 原文齐；All Day/Tentative/空时刻 event_ts=NULL 如实不伪造；md_macro_event
// 现行 ET 口径写径逐字不动（闸语义冻结——12-09 19:00 UTC 事件仍落
// event_date=12-10 幻影行，差异归影子审计量化）。
func TestFFCalPreciseLayerMultiEvent(t *testing.T) {
	pool := testutil.Pool(t)
	c := context.Background()
	if err := pgstore.Migrate(c, pool, "md"); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(pool)
	r.fetch = func(ctx context.Context, url string) ([]byte, error) {
		if strings.Contains(url, "ff_calendar_thisweek") {
			return []byte(`<?xml version="1.0" encoding="windows-1252"?>
<weeklyevents>
<event><title>Federal Funds Rate</title><country>USD</country><date>12-09-2026</date>
<time>7:00pm</time><impact>High</impact><url>/e/101-fed-funds</url></event>
<event><title>FOMC Economic Projections</title><country>USD</country><date>12-09-2026</date>
<time>7:00pm</time><impact>High</impact><url>/e/102-fomc-proj</url></event>
<event><title>FOMC Statement</title><country>USD</country><date>12-09-2026</date>
<time>7:00pm</time><impact>High</impact><url>/e/103-fomc-stmt</url></event>
<event><title>FOMC Press Conference</title><country>USD</country><date>12-09-2026</date>
<time>7:30pm</time><impact>High</impact><url>/e/104-fomc-presser</url></event>
<event><title>CPI y/y</title><country>USD</country><date>12-10-2026</date>
<time>All Day</time><impact>High</impact><url>/e/105-cpi-allday</url></event>
<event><title>Nonfarm Payrolls</title><country>USD</country><date>12-11-2026</date>
<time>Tentative</time><impact>High</impact><url>/e/106-nfp-tentative</url></event>
</weeklyevents>`), nil
		}
		return nil, nil
	}
	if err := r.collectCalendar(c); err != nil {
		t.Fatal(err)
	}
	// 同日四场 FOMC 高冲击=四行共存（slug+时刻键互异不互覆）。
	var n int
	if err := pool.QueryRow(c, `SELECT count(*) FROM md_macro_event_ts
		WHERE source='ffcal' AND kind='fomc' AND src_date='12-09-2026'`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("同日四场应共存四行: n=%d err=%v", n, err)
	}
	// event_ts=UTC 真源：7:00pm→19:00Z、7:30pm→19:30Z（落 12-09 非 12-10）。
	var ts time.Time
	var tz, sdate, stime string
	if err := pool.QueryRow(c, `SELECT event_ts,src_tz,src_date,src_time
		FROM md_macro_event_ts WHERE title='FOMC Statement'`).Scan(&ts, &tz, &sdate, &stime); err != nil {
		t.Fatal("FOMC Statement 精确行缺:", err)
	}
	want := time.Date(2026, 12, 9, 19, 0, 0, 0, time.UTC)
	if !ts.Equal(want) || tz != "UTC" || sdate != "12-09-2026" || stime != "7:00pm" {
		t.Fatalf("精确字段失真 ts=%v tz=%s date=%s time=%s（want %v/UTC/12-09-2026/7:00pm）",
			ts, tz, sdate, stime, want)
	}
	// All Day/Tentative=event_ts NULL 如实（src_time 原文仍在可辨）。
	for _, title := range []string{"CPI y/y", "Nonfarm Payrolls"} {
		var nts *time.Time
		var nst string
		if err := pool.QueryRow(c, `SELECT event_ts,src_time FROM md_macro_event_ts
			WHERE title=$1`, title).Scan(&nts, &nst); err != nil {
			t.Fatal(title, "精确行缺:", err)
		}
		if nts != nil {
			t.Fatalf("%s 无时刻不应伪造 event_ts: %v", title, *nts)
		}
	}
	// 现行日粒度径零改：ffDate ET 口径仍把 19:00Z 事件落 event_date=12-10
	// 幻影行（闸语义冻结——差异归影子审计，本票不修口径）。
	var ed time.Time
	if err := pool.QueryRow(c, `SELECT event_date FROM md_macro_event
		WHERE event_date='2026-12-10' AND source='ffcal'`).Scan(&ed); err != nil {
		t.Fatal("现行径应仍落 12-10（ffDate ET 口径冻结）:", err)
	}
	// 重拍幂等：同键 upsert 不增行。
	if err := r.collectCalendar(c); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(c, `SELECT count(*) FROM md_macro_event_ts
		WHERE source='ffcal'`).Scan(&n); err != nil || n != 6 {
		t.Fatalf("重拍应幂等六行: n=%d err=%v", n, err)
	}
	// 种子日粒度行不被 ffcal 精确事实误删（day| 键共存）。
	var seedN int
	if err := pool.QueryRow(c, `SELECT count(*) FROM md_macro_event_ts
		WHERE source='seed' AND event_ts IS NULL`).Scan(&seedN); err != nil || seedN == 0 {
		t.Fatalf("种子行应在精确层如实共存（event_ts NULL）: n=%d err=%v", seedN, err)
	}
}

// O-99178 锚②：影子窗审计——精确窗 vs 现行全天窗分钟级量化。
// FOMC 19:00Z 事件 legacy_date=12-10（ET 误读幻影日）且 12-10 实有
// md_macro_event 行→day_blocked；候选窗全在 12-09→overlap=0 freed=1440
// spill=2b——「现行封全天/候选窗零交」极差如实量化；CPI 13:30Z 事件
// legacy 同日→overlap=2b freed=1440-2b spill=0。
func TestMacroShadowAuditWindows(t *testing.T) {
	pool := testutil.Pool(t)
	c := context.Background()
	if err := pgstore.Migrate(c, pool, "md"); err != nil {
		t.Fatal(err)
	}
	// 造数（相对日防时锚——审计窗=now-14d..+60d）：base=今+3d；
	// FOMC 19:00Z 事件 ET 误读溢出次日（legacy=base+1）；CPI 13:30Z 同日。
	base := time.Now().UTC().AddDate(0, 0, 3)
	base = time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, time.UTC)
	tsFomc := base.Add(21 * time.Hour) // 21:00Z——EDT/EST 两偏移下 ET 误读皆溢次日（防时锚季节漂移）
	tsCpi := base.Add(13*time.Hour + 30*time.Minute)
	srcDate := base.Format("01-02-2006")
	fomcKey := "ffcal|fed|" + srcDate + "|9:00pm"
	cpiKey := "ffcal|cpi|" + srcDate + "|1:30pm"
	if _, err := pool.Exec(c, `INSERT INTO md_macro_event_ts
		(event_key,kind,title,ccy,impact,src_date,src_time,src_tz,event_ts,source)
		VALUES($1,'fomc','Federal Funds Rate','USD','High',$2,'9:00pm','UTC',$3,'ffcal')`,
		fomcKey, srcDate, tsFomc); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(c, `INSERT INTO md_macro_event_ts
		(event_key,kind,title,ccy,impact,src_date,src_time,src_tz,event_ts,source)
		VALUES($1,'cpi','CPI y/y','USD','High',$2,'1:30pm','UTC',$3,'ffcal')`,
		cpiKey, srcDate, tsCpi); err != nil {
		t.Fatal(err)
	}
	// 现行日粒度行：FOMC 幻影日=base+1、CPI 当日=base（撞种子=DO NOTHING
	// 仍存行→day_blocked 实证不受种子有无影响）。
	if _, err := pool.Exec(c, `INSERT INTO md_macro_event(event_date,kind,title,source) VALUES
		($1,'fomc','FOMC Press Conference','ffcal'),
		($2,'cpi','CPI y/y','ffcal')
		ON CONFLICT (event_date) DO NOTHING`,
		base.AddDate(0, 0, 1), base); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(pool)
	if err := r.macroShadowAudit(c); err != nil {
		t.Fatal(err)
	}
	// FOMC：legacy=base+1（ffDate ET 口径溢出）day_blocked=true；三缓冲窗
	// 全在 base 日→overlap=0 freed=1440 spill=2b。
	wantLegacy := base.AddDate(0, 0, 1)
	for _, b := range []int{30, 60, 120} {
		var ld time.Time
		var has bool
		var ov, fr, sp int
		if err := pool.QueryRow(c, `SELECT legacy_date,day_blocked,overlap_min,freed_min,spill_min
			FROM md_macro_window_audit WHERE event_key=$1 AND buf_min=$2`,
			fomcKey, b).Scan(&ld, &has, &ov, &fr, &sp); err != nil {
			t.Fatal("FOMC 审计行缺 buf=", b, ":", err)
		}
		if !ld.Equal(wantLegacy) || !has {
			t.Fatalf("buf=%d legacy 应 %s 且 day_blocked: ld=%v has=%v", b, wantLegacy.Format("01-02"), ld, has)
		}
		if ov != 0 || fr != 1440 || sp != 2*b {
			t.Fatalf("buf=%d 量化失真 ov=%d fr=%d sp=%d（want 0/1440/%d）", b, ov, fr, sp, 2*b)
		}
	}
	// CPI：legacy=base 同日（13:30Z→18:30Z 不跨日）day_blocked=true；窗全在
	// 当日→overlap=2b freed=1440-2b spill=0。
	var ov, fr, sp int
	if err := pool.QueryRow(c, `SELECT overlap_min,freed_min,spill_min
		FROM md_macro_window_audit WHERE event_key=$1 AND buf_min=60`, cpiKey).Scan(&ov, &fr, &sp); err != nil {
		t.Fatal("CPI 审计行缺:", err)
	}
	if ov != 120 || fr != 1320 || sp != 0 {
		t.Fatalf("CPI buf=60 量化失真 ov=%d fr=%d sp=%d（want 120/1320/0）", ov, fr, sp)
	}
	// 重跑幂等：upsert 不增行（PK=event_key+buf_min）。
	if err := r.macroShadowAudit(c); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(c, `SELECT count(*) FROM md_macro_window_audit`).Scan(&n); err != nil || n != 6 {
		t.Fatalf("审计 upsert 应六行: n=%d err=%v", n, err)
	}
}

// O-99178 锚③：种子行不被 ffcal 精确事实误删 + 无事件日 gate 放行回归
// 同文件并置（gate 本体在 lifecycle——本锚只钉「精确层不碰现行行」）。
func TestMacroEventTSSeedCoexist(t *testing.T) {
	pool := testutil.Pool(t)
	c := context.Background()
	if err := pgstore.Migrate(c, pool, "md"); err != nil {
		t.Fatal(err)
	}
	before := map[string]int{}
	rows, err := pool.Query(c, `SELECT event_key FROM md_macro_event_ts WHERE event_ts IS NULL`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		before[k] = 1
	}
	rows.Close()
	if len(before) == 0 {
		t.Fatal("迁移应把存量日粒度行如实入层（day| 键 event_ts NULL）")
	}
	r := NewRunner(pool)
	r.fetch = func(ctx context.Context, url string) ([]byte, error) {
		if strings.Contains(url, "ff_calendar_thisweek") {
			return []byte(`<weeklyevents><event>
				<title>Federal Funds Rate</title><country>USD</country><date>12-09-2026</date>
				<time>7:00pm</time><impact>High</impact><url>/e/fed</url>
				</event></weeklyevents>`), nil
		}
		return nil, nil
	}
	if err := r.collectCalendar(c); err != nil {
		t.Fatal(err)
	}
	rows, err = pool.Query(c, `SELECT event_key FROM md_macro_event_ts WHERE event_ts IS NULL`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		delete(before, k)
	}
	rows.Close()
	if len(before) != 0 {
		t.Fatalf("ffcal 精确事实误删日粒度行: %v", before)
	}
	// 量级注记：day| 键数=md_macro_event 行数（种子+ffcal 日粒度全量入层）。
	var dayN, evN int
	if err := pool.QueryRow(c, `SELECT count(*) FROM md_macro_event_ts WHERE event_key LIKE 'day|%'`).Scan(&dayN); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(c, `SELECT count(*) FROM md_macro_event`).Scan(&evN); err != nil {
		t.Fatal(err)
	}
	if dayN != evN {
		t.Fatalf("day| 入层数 %d ≠ md_macro_event 行数 %d", dayN, evN)
	}
	fmt.Println("ok")
}
