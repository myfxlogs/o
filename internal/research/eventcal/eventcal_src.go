// eventcal_src.go —— 事件历外源拉取面（O-60840① 源件：FF周历/FOMC钦定表/
// NYSE休市历/OKX名册×Nasdaq财报历——各自 6h 刷新节距 fail-closed 让位）。
package eventcal

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// ── 源① FF 周历 XML（nfs.faireconomy.media——与 notify/calendar.go 同钦定面）──

const ffFeed = "https://nfs.faireconomy.media/ff_calendar_thisweek.xml"

type ffEvent struct {
	Title   string `xml:"title"`
	Country string `xml:"country"`
	Date    string `xml:"date"`
	Time    string `xml:"time"`
	Impact  string `xml:"impact"`
}
type ffWeekly struct {
	Events []ffEvent `xml:"event"`
}

var etLoc = func() *time.Location {
	if l, err := time.LoadLocation("America/New_York"); err == nil {
		return l
	}
	return time.FixedZone("ET", -4*3600)
}()

func (d *Detector) pullFF(ctx context.Context) ([]calEvent, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", ffFeed, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36")
	resp, err := d.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("feed HTTP %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var w ffWeekly
	if err := xml.Unmarshal(body, &w); err != nil { // FF 声明 windows-1252——ASCII 事件面 ASCII 安全子集
		return nil, err
	}
	var out []calEvent
	for _, e := range w.Events {
		if impactRank(e.Impact) < 2 { // Medium+（Low 噪音不入历）
			continue
		}
		at := ffTime(e.Date, e.Time)
		if at.IsZero() {
			continue
		}
		slug := fmt.Sprintf("ff-%s-%s", e.Date, slugify(e.Title))
		out = append(out, calEvent{Slug: slug,
			Title: fmt.Sprintf("%s %s", e.Country, e.Title), At: at})
	}
	return out, nil
}

func impactRank(s string) int {
	switch strings.ToLower(s) {
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	}
	return 0
}

func ffTime(d, tm string) time.Time {
	tm = strings.ToLower(strings.TrimSpace(tm))
	for _, f := range []string{"01-02-2006 3:04pm", "01-02-2006 15:04"} {
		if t, err := time.ParseInLocation(f, d+" "+tm, etLoc); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(s)
	s = nonSlug.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

// ── 源② FOMC 钦定静态表（federalreserve.gov fomccalendars 公示日程，
// Last Update 2026-11-18 在案；事件时=决议声明日 14:00 ET——市场冲击点）──

var fomcDates = []string{ // 会议次日（声明日）YYYY-MM-DD
	"2026-01-28", "2026-03-18", "2026-04-29", "2026-06-17",
	"2026-07-29", "2026-09-16", "2026-10-28", "2026-12-09",
	"2027-01-27", "2027-03-17", "2027-04-28", "2027-06-09",
	"2027-07-28", "2027-09-15", "2027-10-27", "2027-11-17",
}

func fomcEvents(now time.Time) []calEvent {
	var out []calEvent
	for _, ds := range fomcDates {
		t, err := time.ParseInLocation("2006-01-02 15:04", ds+" 14:00", etLoc)
		if err != nil {
			continue
		}
		at := t.UTC()
		if at.Before(now.Add(-40*24*time.Hour)) || at.After(now.Add(400*24*time.Hour)) {
			continue
		}
		out = append(out, calEvent{Slug: "fomc-" + ds,
			Title: "FOMC 利率决议", At: at})
	}
	return out
}

// ── 源③ NYSE 休市规则历（元旦/MLK/华盛顿/耶稣受难日(computus)/
// 纪念日/Juneteenth/独立日/劳工/感恩/圣诞——周六日顺延观测规）──

func nyseHolidays(now time.Time) []calEvent {
	var out []calEvent
	for y := now.Year() - 1; y <= now.Year()+2; y++ {
		put := func(m, d int, name string) {
			t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
			switch t.Weekday() {
			case time.Saturday:
				d--
			case time.Sunday:
				d++
			}
			out = append(out, calEvent{Slug: fmt.Sprintf("holi-%d-%02d-%02d", y, m, d),
				Title: "美股休市 " + name, At: time.Date(y, time.Month(m), d, 12, 0, 0, 0, time.UTC)})
		}
		put(1, 1, "元旦")
		put(1, nthWeekday(y, 1, time.Monday, 3), "马丁路德金日")
		put(2, nthWeekday(y, 2, time.Monday, 3), "华盛顿诞辰")
		// 纪念日=5月最后周一
		mem := time.Date(y, 5, 31, 0, 0, 0, 0, time.UTC)
		for mem.Weekday() != time.Monday {
			mem = mem.AddDate(0, 0, -1)
		}
		put(5, mem.Day(), "阵亡将士纪念日")
		// 耶稣受难日=复活节-2d
		e := easterSunday(y)
		gf := e.AddDate(0, 0, -2)
		put(int(gf.Month()), gf.Day(), "耶稣受难日")
		put(6, 19, "Juneteenth")
		put(7, 4, "独立日")
		put(9, nthWeekday(y, 9, time.Monday, 1), "劳工节")
		put(11, nthWeekday(y, 11, time.Thursday, 4), "感恩节")
		put(12, 25, "圣诞节")
	}
	return out
}

func nthWeekday(y, m int, wd time.Weekday, n int) int {
	first := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
	return 1 + ((int(wd) - int(first.Weekday()) + 7) % 7) + (n-1)*7
}

// easterSunday Anonymous Gregorian computus。
func easterSunday(y int) time.Time {
	a := y % 19
	b, c := y/100, y%100
	d, e := b/4, b%4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i, k := c/4, c%4
	l := (32 + 2*e + 2*i - h - k) % 7
	mm := (a + 11*h + 22*l) / 451
	month := (h + l - 7*mm + 114) / 31
	day := ((h + l - 7*mm + 114) % 31) + 1
	return time.Date(y, time.Month(month), day, 0, 0, 0, 0, time.UTC)
}

// ── 源④ OKX 股票代币名册（instCategory=3 实拉——与 instcensus 同供给面
// 自包含直拉不 import data 层）+ Nasdaq 财报历（前瞻 14d 日拉）──

const okxInstruments = "https://www.okx.com/api/v5/public/instruments?instType=SPOT"
const nasdaqEarnings = "https://api.nasdaq.com/api/calendar/earnings?date=%s"

func (d *Detector) pullRoster(ctx context.Context) (map[string]bool, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", okxInstruments, nil)
	resp, err := d.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var body struct {
		Data []struct {
			InstID       string `json:"instId"`
			InstCategory string `json:"instCategory"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, err
	}
	r := map[string]bool{}
	for _, it := range body.Data {
		if it.InstCategory != "3" {
			continue
		}
		base := strings.TrimSuffix(strings.TrimPrefix(it.InstID, "X"), "-USDT")
		base = strings.TrimSuffix(base, "-USDC")
		if base != it.InstID && base != "" {
			r[strings.ToUpper(base)] = true
		}
	}
	return r, nil
}

func (d *Detector) pullNasdaq(ctx context.Context, now time.Time) ([]calEvent, error) {
	var out []calEvent
	for i := 0; i < 14; i++ {
		day := now.Add(time.Duration(i) * 24 * time.Hour).UTC().Format("2006-01-02")
		req, _ := http.NewRequestWithContext(ctx, "GET",
			fmt.Sprintf(nasdaqEarnings, day), nil)
		req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36")
		req.Header.Set("Accept", "application/json")
		resp, err := d.http.Do(req)
		if err != nil {
			return nil, err
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("nasdaq HTTP %d", resp.StatusCode)
		}
		var w struct {
			Data struct {
				Rows []struct {
					Symbol string `json:"symbol"`
					Name   string `json:"name"`
					Time   string `json:"time"`
				} `json:"rows"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &w); err != nil {
			return nil, err
		}
		// 财报时点：pre-market→当日 12:30 UTC(08:30ET) / after-hours→21:00 UTC(16:30ET)
		for _, r := range w.Data.Rows {
			if !d.roster[strings.ToUpper(r.Symbol)] {
				continue
			}
			t, _ := time.Parse("2006-01-02", day)
			at := t.Add(12*time.Hour + 30*time.Minute) // pre-market 缺省锚
			if strings.Contains(r.Time, "after") {
				at = t.Add(21 * time.Hour)
			}
			out = append(out, calEvent{Slug: fmt.Sprintf("earn-%s-%s", r.Symbol, day),
				Title: fmt.Sprintf("%s 财报(%s)", r.Name, r.Symbol), At: at.UTC()})
		}
	}
	return out, nil
}
