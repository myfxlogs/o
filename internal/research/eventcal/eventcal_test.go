package eventcal

import (
	"testing"
	"time"
)

func TestFFParse(t *testing.T) {
	// 源桩——pullFF 走 http 不可桩；直接验 ffTime/impactRank/slugify 纯面
	if got := ffTime("12-10-2026", "8:30am"); got.IsZero() {
		t.Fatal("ffTime 解析败")
	}
	if impactRank("High") != 3 || impactRank("Medium") != 2 || impactRank("Low") != 1 {
		t.Fatal("impactRank 阶错")
	}
	if s := slugify("FOMC Meeting Minutes"); s != "fomc-meeting-minutes" {
		t.Fatalf("slugify=%q", s)
	}
}

func TestFOMC30dCoverage(t *testing.T) {
	now := time.Now()
	var hit bool
	for _, e := range fomcEvents(now) {
		if !e.At.Before(now) && e.At.Before(now.Add(30*24*time.Hour)) {
			hit = true
		}
	}
	if !hit {
		t.Fatal("未来30d无FOMC在册——验收锚断")
	}
	// 2026-12-09 FOMC 声明日钉值在案
	found := false
	for _, e := range fomcEvents(now) {
		if e.Slug == "fomc-2026-12-09" {
			found = true
		}
	}
	if !found {
		t.Fatal("fomc-2026-12-09 缺席钉值表")
	}
}

func TestHolidays(t *testing.T) {
	hols := nyseHolidays(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	m := map[string]calEvent{}
	for _, h := range hols {
		m[h.Slug] = h
	}
	// 2026-12-25 周五=圣诞节当日
	if _, ok := m["holi-2026-12-25"]; !ok {
		t.Fatal("圣诞节缺席")
	}
	// 2026-07-04 周六→观测前移 07-03 周五
	if _, ok := m["holi-2026-07-03"]; !ok {
		t.Fatal("独立日观测日(07-03)缺席")
	}
	// 2026-11-26=感恩节（第4周四）
	if _, ok := m["holi-2026-11-26"]; !ok {
		t.Fatal("感恩节缺席")
	}
	// 复活节 computus 锚：2026-04-05=复活节→受难日 04-03
	if _, ok := m["holi-2026-04-03"]; !ok {
		t.Fatal("耶稣受难日缺席")
	}
}

func TestPlanPhases(t *testing.T) {
	d := &Detector{events: []calEvent{
		{Kind: "FOMC", Slug: "fomc-x", Title: "FOMC", At: time.Date(2026, 12, 9, 19, 0, 0, 0, time.UTC)},
		{Kind: "休市", Slug: "holi-x", Title: "休市", At: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)},
	}}
	cases := []struct {
		now  time.Time
		want map[string]string // slug -> phase（空=不应出）
	}{
		{time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC), map[string]string{"fomc-x": "pre"}},
		{time.Date(2026, 12, 9, 20, 0, 0, 0, time.UTC), map[string]string{"fomc-x": "post"}},
		{time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC), map[string]string{}},                // post 窗(6h)已过=零帧
		{time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC), map[string]string{"holi-x": "post"}}, // 休市 post=30h
	}
	for i, c := range cases {
		rows := d.plan(c.now)
		got := map[string]string{}
		for _, r := range rows {
			got[r.Slug] = r.Phase
		}
		for slug, ph := range c.want {
			if got[slug] != ph {
				t.Fatalf("case%d slug=%s want=%s got=%v rows=%v", i, slug, ph, got, rows)
			}
		}
		if len(rows) != len(c.want) {
			t.Fatalf("case%d rows数=%d want=%d rows=%v", i, len(rows), len(c.want), rows)
		}
	}
}
